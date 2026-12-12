#!/usr/bin/env bash
# Instala a nuvem num Ubuntu ou Debian, perguntando o que precisa. O acesso fica só por SSH (ADR 0011):
#   bash scripts/instalar-servidor.sh
# Pode rodar de novo quando quiser: o que já está feito é mantido, e nenhum arquivo é apagado. Serve
# também para terminar o que ficou para depois, como o disco do backup.
set -euo pipefail
cd "$(dirname "$0")/.."

# As perguntas leem daqui. Os programas chamados não: um deles poderia engolir as respostas.
exec 3<&0 < /dev/null

titulo() { printf '\n== %s\n' "$*"; }
avisar() { printf 'ATENÇÃO: %s\n' "$*"; }
falhar() {
  printf '\nErro: %s\n' "$*" >&2
  exit 1
}
perguntar() { # variável, texto, padrão
  local resposta=
  printf '%s%s: ' "$2" "${3:+ [$3]}"
  read -r resposta <&3 || falhar 'a instalação foi interrompida. Rode de novo para continuar'
  printf -v "$1" '%s' "${resposta:-${3:-}}"
}
ler_env() { sed -n "s/^$1=//p" .env | tail -1; }
gravar_env() { # troca a linha, mesmo com # na frente, ou acrescenta
  local novo
  novo="$(mktemp .env.XXXXXX)"
  CHAVE="$1" VALOR="$2" awk '
    BEGIN { c = ENVIRON["CHAVE"]; v = ENVIRON["VALOR"] }
    $0 ~ "^#?" c "=" { if (!feito) print c "=" v; feito = 1; next }
    { print }
    END { if (!feito) print c "=" v }' .env > "$novo"
  chmod 600 "$novo"
  mv "$novo" .env
}

titulo 'Conferindo o computador'
. /etc/os-release
case "$ID" in ubuntu | debian) ;; *) falhar "este instalador é para Ubuntu ou Debian, e este é $PRETTY_NAME" ;; esac
case "$(dpkg --print-architecture)" in amd64 | arm64) ;; *) falhar 'é preciso um computador de 64 bits' ;; esac
[ "$(awk '/^MemTotal/ { print int($2 / 1024) }' /proc/meminfo)" -ge 3500 ] || avisar 'este computador tem menos de 4 GB de memória. A instalação pode falhar ou ficar lenta'
SUDO=
if [ "$(id -u)" != 0 ]; then
  command -v sudo > /dev/null || falhar 'falta o sudo. Entre como root e rode de novo'
  SUDO=sudo
  sudo true || falhar 'a sua conta precisa poder usar o sudo'
fi
echo "$PRETTY_NAME"

titulo 'Instalando o que falta'
export DEBIAN_FRONTEND=noninteractive
$SUDO apt-get update -qq
$SUDO apt-get install -y -qq ca-certificates curl openssh-server procps iproute2 > /dev/null
if ! docker compose version > /dev/null 2>&1; then
  # Como na página oficial: https://docs.docker.com/engine/install/ubuntu/
  $SUDO install -m 0755 -d /etc/apt/keyrings
  $SUDO curl -fsSL "https://download.docker.com/linux/$ID/gpg" -o /etc/apt/keyrings/docker.asc
  $SUDO chmod a+r /etc/apt/keyrings/docker.asc
  $SUDO tee /etc/apt/sources.list.d/docker.sources > /dev/null << FIM
Types: deb
URIs: https://download.docker.com/linux/$ID
Suites: ${UBUNTU_CODENAME:-$VERSION_CODENAME}
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
FIM
  $SUDO apt-get update -qq
  $SUDO apt-get install -y -qq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin > /dev/null
fi
$SUDO systemctl enable --now docker > /dev/null 2>&1 || true
[ -z "$SUDO" ] || $SUDO usermod -aG docker "$(id -un)"
for i in $(seq 60); do
  ! $SUDO docker info > /dev/null 2>&1 || break
  [ "$i" != 60 ] || falhar 'o Docker não ligou. Veja o motivo com: sudo journalctl -u docker -n 30'
  sleep 1
done
echo "Docker $($SUDO docker version --format '{{.Server.Version}}')"
# Um computador de mesa dorme sozinho, e a nuvem dormiria junto.
$SUDO systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target > /dev/null 2>&1 || true

titulo 'Configuração'
bash scripts/gerar-segredos.sh > /dev/null
compose() { $SUDO docker compose "$@"; }
gravar_env COMPOSE_FILE docker-compose.yml

dados="$(ler_env DATA_DIR)"
if [ -z "$dados" ] || [ "$dados" = ./dados ]; then
  while :; do
    perguntar dados 'Pasta onde ficarão os arquivos da nuvem' /srv/conceito
    [[ "$dados" =~ ^/[A-Za-z0-9._/-]+$ && ! "$dados" =~ ^/+$ ]] && break
    echo 'Use um caminho completo, sem espaços nem acentos, como /srv/conceito.'
  done
  $SUDO mkdir -p "$dados"
  # Uma pasta que já tem coisas pode ser de outro programa. A da própria nuvem tem a marca dela.
  if [ -n "$($SUDO ls -A "$dados")" ] && ! $SUDO test -f "$dados/.conceito-cloud"; then
    falhar "a pasta $dados já tem outras coisas. Rode de novo e escolha uma pasta nova"
  fi
  $SUDO chown 1000:1000 "$dados"
  gravar_env DATA_DIR "$dados"
fi
echo "Arquivos em $dados"

if [ -z "$(ler_env VITE_FIREBASE_API_KEY)" ]; then
  echo
  echo 'Login com o Google. No console do Firebase, em Configurações do projeto, Seus apps, copie o bloco'
  echo '"firebaseConfig", cole aqui e aperte Enter até continuar. (Só Enter: deixar para depois.)'
  bloco=
  while read -r linha <&3 && [ -n "$linha" ]; do
    bloco+="$linha"$'\n'
    [[ "$linha" != *'}'* ]] || break
  done
  valor() { sed -nE "s/.*\"?$1\"?[[:space:]]*:[[:space:]]*[\"']([A-Za-z0-9._:-]+)[\"'].*/\1/p" <<< "$bloco" | head -1; }
  if [ -n "$bloco" ]; then
    chave="$(valor apiKey)" dominio="$(valor authDomain)" projeto="$(valor projectId)" app="$(valor appId)"
    [ -n "$chave" ] && [ -n "$dominio" ] && [ -n "$projeto" ] && [ -n "$app" ] ||
      falhar 'não achei apiKey, authDomain, projectId e appId no que foi colado. Rode de novo e cole o bloco inteiro'
    gravar_env VITE_FIREBASE_AUTH_DOMAIN "$dominio"
    gravar_env VITE_FIREBASE_PROJECT_ID "$projeto"
    gravar_env VITE_FIREBASE_APP_ID "$app"
    gravar_env VITE_FIREBASE_API_KEY "$chave" # por último: é ela que diz se esta parte já foi feita
  fi
fi
google="$(ler_env VITE_FIREBASE_API_KEY)"
[ -n "$google" ] && echo "Login com o Google: projeto $(ler_env VITE_FIREBASE_PROJECT_ID)" || avisar 'sem o Firebase, só o acesso de emergência funciona'

perfis="$(ler_env COMPOSE_PROFILES)"
# O valor de exemplo, ainda comentado, não conta: ler_env só vê linhas valendo.
if [[ ",$perfis," != *,backup,* ]]; then
  echo
  echo 'Backup. Precisa de um disco USB já montado (guia de instalação, "Discos").'
  while :; do
    perguntar destino 'Pasta do disco de backup, como /mnt/backup (só Enter: deixar para depois)' ''
    [ -n "$destino" ] || break
    if mountpoint -q "$destino"; then
      [ "$(stat -c %d "$destino")" != "$($SUDO stat -c %d "$dados")" ] || { echo 'Esse é o mesmo disco dos arquivos: se ele quebrar, perde-se tudo. Use outro.'; continue; }
      gravar_env BACKUP_DIR "$destino"
      perfis="${perfis:+$perfis,}backup"
      break
    fi
    echo "Não há disco montado em $destino."
  done
fi
gravar_env COMPOSE_PROFILES "$perfis"

titulo 'Preparando a nuvem (a primeira vez demora alguns minutos)'
compose build --quiet
if [[ ",$perfis," == *,backup,* ]]; then
  compose run --rm backup iniciar || falhar 'não consegui preparar o disco de backup'
fi
if [ -z "$(compose ps -q web)" ] && [ -n "$($SUDO ss -Hltn 'sport = :18080')" ]; then
  falhar 'outro programa deste computador usa a porta 18080, que é a da nuvem. Veja qual: sudo ss -ltnp | grep 18080'
fi
compose up -d --remove-orphans
for i in $(seq 120); do
  ! curl -fsS http://127.0.0.1:18080/health > /dev/null 2>&1 || break
  [ "$i" != 120 ] || falhar 'a nuvem não respondeu. Veja o motivo com: sudo docker compose logs --tail 50'
  sleep 2
done
echo 'A nuvem está no ar.'

titulo 'Quem pode entrar'
autorizar() { # e-mail, nome, opção
  local saida
  if saida="$(compose exec -T api node apps/api/dist/cli/usuario.js criar "$@" 2>&1)"; then
    echo "$saida"
  elif [[ "$saida" == *'já está autorizado'* ]]; then
    echo "$1 já estava autorizado"
  else
    echo "$saida"
    return 1
  fi
}
if [ "$(compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Atc "select count(*) from users where ativo"')" = 0 ]; then
  while :; do
    perguntar email 'Seu e-mail do Google (você será o administrador)' ''
    [ -n "$email" ] || continue
    perguntar nome 'Seu nome' "$email"
    ! autorizar "$email" "$nome" --admin || break
  done
fi
while :; do
  perguntar email 'E-mail de mais alguém que vai usar (só Enter: ninguém mais)' ''
  [ -n "$email" ] || break
  perguntar nome 'Nome da pessoa' "$email"
  autorizar "$email" "$nome" || true
done

if [ -z "$(ler_env EMERGENCIA_SENHA_HASH)" ]; then
  echo
  echo 'Senha de emergência: deixa o administrador entrar se o Google estiver fora do ar.'
  while :; do
    printf 'Crie uma com 14 caracteres ou mais (só Enter: não usar): '
    read -rs senha <&3 || senha=
    echo
    [ -n "$senha" ] || break
    printf 'Repita: '
    read -rs outra <&3 || outra=
    echo
    [ "$senha" = "$outra" ] || { echo 'As senhas são diferentes.'; continue; }
    if linha="$(printf '%s' "$senha" | compose exec -T api node apps/api/dist/cli/senha-emergencia.js 2>&1)" && [[ "$linha" == EMERGENCIA_SENHA_HASH=* ]]; then
      gravar_env EMERGENCIA_SENHA_HASH "${linha#*=}"
      compose up -d > /dev/null 2>&1
      echo 'Senha de emergência ligada.'
      break
    fi
    echo "$linha"
  done
  unset senha outra
fi

titulo 'SSH'
$SUDO systemctl enable --now ssh > /dev/null 2>&1 || true
if command -v ufw > /dev/null && $SUDO ufw status | grep -q '^Status: active'; then
  $SUDO ufw allow OpenSSH > /dev/null
fi
bash scripts/fechar-senha-ssh.sh

ip_local="$(ip -4 route get 1.1.1.1 2> /dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' || true)"
titulo 'Pronto'
cat << FIM
1. Anote no gerenciador de senhas, FORA deste computador, a senha do backup. Sem ela, ele não abre:
      grep BACKUP_SENHA $PWD/.env
2. No Windows, abra o programa da Conceito Cloud, escolha "Por SSH" e use o endereço ${ip_local:-deste computador}.
   Ele mostra um comando: rode-o aqui, dentro de $PWD.
3. Para usar de fora da empresa, libere uma porta no roteador:
      docs/guia-de-instalacao.md, "Usar de qualquer lugar"
FIM
[[ ",$perfis," == *,backup,* ]] || avisar 'o backup NÃO está ligado. Conecte um disco USB e rode este instalador de novo.'
[ -n "$google" ] || avisar 'falta o login com o Google. Rode este instalador de novo com o bloco do Firebase.'
