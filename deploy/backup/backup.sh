#!/bin/bash
# Backup da Conceito Cloud (ADR 0009): banco, arquivos e .env num repositório restic cifrado.
#
#   agenda      (padrão) fica no ar: todo dia, na HORA; no domingo confere o repositório; no dia 1
#               testa a restauração. Se o computador estava desligado na hora, faz ao ligar.
#   iniciar     cria o repositório no disco. Só à mão, e uma vez: se a agenda criasse, um disco
#               desconectado viraria um backup no disco do próprio servidor, sem ninguém notar.
#   agora       faz um backup
#   conferir    verifica o repositório e lê uma parte dos dados
#   testar      prova que o último backup serve: restaura o banco e confere o hash de cada arquivo
#   restaurar   põe o último backup em /dados e no banco, que precisam estar vazios
#   estado      quando foi o último de cada, e falha se algo estiver atrasado
set -euo pipefail

export RESTIC_REPOSITORY="${RESTIC_REPOSITORY:-/backup/conceito}" RESTIC_CACHE_DIR=/estado/cache
DADOS="${DADOS:-/dados}"
ESTADO="${ESTADO:-/estado}"
HORA="${HORA:-03:00}"
MARCA=.conceito-cloud

log() { echo "backup: $(date '+%F %T') $*"; }
erro() { log "ERRO: $*" >&2; return 1; }
feito() { date +%s > "$ESTADO/$1.novo" && mv "$ESTADO/$1.novo" "$ESTADO/$1"; }
idade() { echo $(( $(date +%s) - $(cat "$ESTADO/$1" 2>/dev/null || echo 0) )); }

disco() {
  [ -n "${RESTIC_PASSWORD:-}" ] || { erro 'falta a BACKUP_SENHA no .env'; return 1; }
  [ -f "$RESTIC_REPOSITORY/config" ] ||
    erro "não achei o repositório. O disco de backup está conectado? No primeiro uso: docker compose run --rm backup iniciar"
}

iniciar() {
  [ -n "${RESTIC_PASSWORD:-}" ] || { erro 'falta a BACKUP_SENHA no .env'; return 1; }
  [ ! -f "$RESTIC_REPOSITORY/config" ] || { log 'o repositório já existe'; return 0; }
  restic init
}

agora() {
  disco || return 1
  # Disco de dados desmontado é uma pasta vazia: copiá-la apagaria o valor das cópias seguintes.
  [ -f "$DADOS/$MARCA" ] || { erro "$DADOS não é a pasta da nuvem (disco desmontado?)"; return 1; }
  restic unlock --quiet || true # trava deixada por uma queda de energia; as em uso ficam
  local rodada
  rodada="$(date +%Y%m%d-%H%M%S)"
  # O banco primeiro. O que mudar nos arquivos até a cópia deles, a reconciliação da api acerta.
  restic backup --quiet --host conceito --tag "rodada=$rodada" \
    --stdin-filename banco.dump --stdin-from-command -- pg_dump --format=custom --compress=0 || { erro 'a cópia do banco falhou'; return 1; }
  # Código 3: algum arquivo não pôde ser lido. A cópia existe, mas não está completa.
  restic backup --quiet --host conceito --tag "rodada=$rodada" --exclude "$DADOS/.tmp" "$DADOS" /config ||
    { erro 'a cópia dos arquivos falhou ou ficou incompleta'; return 1; }
  feito backup
  log "feito ($rodada)"
  restic forget --quiet --host conceito --group-by host,paths \
    --keep-daily 7 --keep-weekly 4 --keep-monthly 12 --prune || { erro 'não consegui limpar as cópias antigas'; return 1; }
}

conferir() {
  disco || return 1
  restic check --quiet --read-data-subset=5% || { erro 'o repositório tem defeito: troque o disco e comece outro'; return 1; }
  feito conferencia
  log 'repositório conferido'
}

# rodada mais recente que tem as duas partes
ultima() {
  restic snapshots --host conceito --json | tr -d ' \n' | grep -o '"rodada=[0-9-]*"' | sort | uniq -c | awk '$1 >= 2 { print $2 }' |
    tail -1 | tr -d '"' | grep . || erro 'não há backup completo'
}

parte() { # id do snapshot de um caminho, na rodada
  restic snapshots --host conceito --tag "$1" --path "$2" --json | tr -d ' \n' | grep -o '"id":"[0-9a-f]*"' | tail -1 | cut -d'"' -f4 | grep .
}

# Arquivos e versões que o banco diz que existem: hash, tamanho e caminho, separados por tab.
ESPERADOS="
WITH RECURSIVE t AS (
  SELECT n.id, n.tipo, n.sha256, n.tamanho, 'arquivos/' || s.raiz || '/' || n.nome AS c
  FROM nodes n JOIN spaces s ON s.id = n.space_id WHERE n.parent_id IS NULL AND n.excluido_em IS NULL
  UNION ALL
  SELECT n.id, n.tipo, n.sha256, n.tamanho, t.c || '/' || n.nome FROM nodes n JOIN t ON n.parent_id = t.id WHERE n.excluido_em IS NULL
)
SELECT sha256, tamanho, c FROM t WHERE tipo = 'arquivo'
UNION ALL SELECT sha256, tamanho, caminho FROM versions"

testar() (
  disco || return 1
  rodada="$(ultima)" || return 1
  log "testando a restauração de $rodada"
  tmp="$(mktemp -d)"
  chmod 711 "$tmp"
  banco="$tmp/pg"
  mkdir "$banco" "$tmp/s" && chown postgres "$banco" "$tmp/s"
  limpar() {
    [ ! -f "$banco/postmaster.pid" ] || gosu postgres pg_ctl -D "$banco" -m immediate stop > /dev/null || true
    rm -rf "$tmp"
  }
  trap limpar EXIT
  # Um PostgreSQL só para isto, sem rede: o de verdade não é tocado.
  unset PGHOST PGPASSWORD PGUSER PGDATABASE
  gosu postgres initdb -D "$banco" --auth=trust --encoding=UTF8 > /dev/null
  gosu postgres pg_ctl -D "$banco" -w -o "-c listen_addresses='' -c unix_socket_directories='$tmp/s' -c fsync=off" -l "$banco/log" start > /dev/null
  export PGHOST="$tmp/s" PGUSER=postgres
  createdb teste
  restic dump --quiet "$(parte "$rodada" /banco.dump)" /banco.dump | pg_restore --no-owner --no-privileges --exit-on-error -d teste ||
    { erro 'o banco do backup não restaurou'; return 1; }
  psql -d teste -AtF $'\t' -c "$ESPERADOS" | sort > "$tmp/esperados" ||
    { erro 'não consegui ler a lista de arquivos no banco restaurado'; return 1; }
  # Os arquivos passam por um cano, do disco de backup ao sha256sum: não é preciso espaço livre.
  cat > "$tmp/somar" <<'S'
#!/bin/sh
printf '%s\t%s\t%s\n' "$(sha256sum | cut -d' ' -f1)" "$TAR_SIZE" "$TAR_FILENAME"
S
  chmod 755 "$tmp/somar"
  restic dump --quiet --archive tar "$(parte "$rodada" "$DADOS")" "$DADOS" | tar -x --to-command="$tmp/somar" > "$tmp/bruto" ||
    { erro 'os arquivos do backup não puderam ser lidos por inteiro'; return 1; }
  sed -E "s#\t(\./|/)?(${DADOS#/}/)?#\t#2" "$tmp/bruto" | sort > "$tmp/achados"
  comm -23 "$tmp/esperados" "$tmp/achados" > "$tmp/faltam"
  total="$(wc -l < "$tmp/esperados")" faltam="$(wc -l < "$tmp/faltam")"
  # Entre a cópia do banco e a dos arquivos alguém pode ter mexido em algo. Poucos é normal.
  if [ "$faltam" -gt $(( total / 100 + 5 )) ] || { [ "$total" -gt 0 ] && [ "$faltam" -eq "$total" ]; }; then
    cut -f3 "$tmp/faltam" | head -20 >&2
    erro "$faltam de $total arquivos não conferem"
    return 1
  fi
  feito teste
  log "a restauração funciona: $(( total - faltam )) de $total arquivos conferem"
  [ "$faltam" -eq 0 ] || { log 'mudaram durante a cópia:'; cut -f3 "$tmp/faltam"; }
)

restaurar() {
  disco || return 1
  [ -z "$(ls -A "$DADOS" | grep -v '^\.conceito-cloud$' || true)" ] || { erro "$DADOS não está vazia. Nada foi mudado"; return 1; }
  [ "$(psql -Atc "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")" = 0 ] || { erro 'o banco não está vazio. Nada foi mudado'; return 1; }
  local rodada
  rodada="$(ultima)" || return 1
  log "restaurando $rodada"
  # Os arquivos primeiro: se parar no meio, o banco continua vazio e a api não sobe pela metade.
  restic restore "$(parte "$rodada" "$DADOS"):$DADOS" --target "$DADOS" --verify || return 1
  restic dump --quiet "$(parte "$rodada" /banco.dump)" /banco.dump | pg_restore --no-owner --no-privileges --exit-on-error --single-transaction -d "$PGDATABASE" || return 1
  # Avisa os computadores que a nuvem voltou no tempo. Sem isto, eles trocariam as edições feitas
  # depois do backup pelas antigas.
  psql -qv ON_ERROR_STOP=1 -c 'UPDATE nuvem SET geracao = gen_random_uuid()' || { erro 'NÃO suba a nuvem: falhou a marca da restauração. Esvazie o banco e a pasta de dados e tente de novo'; return 1; }
  log 'restaurado. O .env da época: docker compose run --rm backup mostrar-env'
}

mostrar_env() { disco && restic dump --quiet "$(parte "$(ultima)" "$DADOS")" /config/.env; }

estado() {
  local ruim=0 nome limite
  for nome in backup:26 conferencia:192 teste:792; do
    limite="${nome#*:}" nome="${nome%:*}"
    if [ ! -f "$ESTADO/$nome" ]; then
      echo "$nome: nunca"
      [ "$nome" != backup ] || ruim=1
    else
      echo "$nome: há $(( $(idade "$nome") / 3600 )) h"
      [ "$(idade "$nome")" -lt $(( limite * 3600 )) ] || { echo '  ATRASADO'; ruim=1; }
    fi
  done
  [ ! -f "$ESTADO/falhou" ] || { echo "última tentativa falhou: $(cat "$ESTADO/falhou")"; ruim=1; }
  return $ruim
}

rotina() {
  local falhas=''
  agora || falhas="$falhas backup"
  if [ -z "$falhas" ]; then
    [ "$(idade conferencia)" -lt $(( 6 * 86400 + 43200 )) ] || conferir || falhas="$falhas conferencia"
    [ "$(idade teste)" -lt $(( 29 * 86400 + 43200 )) ] || testar || falhas="$falhas teste"
  fi
  if [ -n "$falhas" ]; then echo "$(date '+%F %T')$falhas" > "$ESTADO/falhou"; else rm -f "$ESTADO/falhou"; fi
}

agenda() {
  trap 'exit 0' TERM INT
  log "todo dia às $HORA"
  while :; do
    local agora_s alvo espera
    agora_s="$(date +%s)"
    alvo="$(date -d "$(date +%F) $HORA" +%s)"
    [ "$alvo" -gt "$agora_s" ] || alvo=$(( alvo + 86400 ))
    # Perdeu a hora (estava desligado), ou a última falhou: não espera até amanhã.
    if [ "$(idade backup)" -ge $(( 23 * 3600 )) ]; then
      rotina
      espera=3600
      [ -f "$ESTADO/falhou" ] || continue
      [ $(( alvo - agora_s )) -gt "$espera" ] || espera=$(( alvo - agora_s ))
      sleep "$espera" & wait $!
      # Sai para o Docker subir outra vez: só assim um disco conectado depois aparece aqui dentro.
      exit 1
    fi
    sleep $(( alvo - agora_s )) & wait $!
    rotina
  done
}

mkdir -p "$ESTADO"
case "${1:-agenda}" in
  agenda | iniciar | agora | conferir | testar | restaurar | estado) "${1:-agenda}" ;;
  mostrar-env) mostrar_env ;;
  *) sed -n '2,/^set /p' "$0" | grep '^#'; exit 2 ;;
esac
