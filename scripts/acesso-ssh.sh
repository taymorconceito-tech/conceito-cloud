#!/usr/bin/env bash
# Deixa um computador chegar à nuvem por um túnel SSH, sem o Tailscale (ADR 0011). O próprio programa
# do Windows mostra o comando pronto, com a chave dele:
#   sudo bash scripts/acesso-ssh.sh autorizar <nome> "<chave pública>" [<identidade do servidor>]
#   sudo bash scripts/acesso-ssh.sh listar
#   sudo bash scripts/acesso-ssh.sh revogar <nome>
# A chave só abre o caminho até a nuvem, que ainda pede o login. Ela não dá terminal, arquivos nem
# outras portas do servidor.
set -euo pipefail

USUARIO=conceito-nuvem
NUVEM=127.0.0.1:18080
PASTA=/etc/conceito-nuvem
CHAVES=$PASTA/authorized_keys
REGRAS=/etc/ssh/sshd_config.d/10-conceito-nuvem.conf

falhar() {
  echo "Erro: $*" >&2
  exit 1
}
uso() { sed -n '2,8s/^# \{0,1\}//p' "$0"; }

# O caminho do sshd nem sempre está no PATH do sudo.
PATH=$PATH:/usr/sbin:/sbin

regras() {
  cat << FIM
# Criado por scripts/acesso-ssh.sh da Conceito Cloud: só o túnel até a nuvem.
Match User $USUARIO
    AuthorizedKeysFile $CHAVES
    AuthenticationMethods publickey
    PasswordAuthentication no
    KbdInteractiveAuthentication no
    AllowTcpForwarding local
    PermitOpen $NUVEM
    PermitListen none
    AllowStreamLocalForwarding no
    AllowAgentForwarding no
    X11Forwarding no
    PermitTunnel no
    PermitTTY no
    MaxSessions 0
    ClientAliveInterval 30
    ClientAliveCountMax 4
FIM
}

# tem_regra diz se uma linha vale mesmo para o nosso usuário, já com o resto da configuração do SSH.
tem_regra() {
  local efetivas
  efetivas="$(sshd -T -C "user=$USUARIO,host=computador,addr=192.0.2.1,laddr=192.0.2.2,lport=22" 2> /dev/null)" || return 1
  grep -qiE "$1" <<< "$efetivas"
}

recarregar() {
  # Com o sshd ligado por demanda (Ubuntu novo) não há o que recarregar: cada conexão lê as regras.
  systemctl reload ssh 2> /dev/null || systemctl reload sshd 2> /dev/null || pkill -HUP -o -x sshd || true
}

preparar() {
  id "$USUARIO" > /dev/null 2>&1 ||
    useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin "$USUARIO"
  # "*" em vez de "!": nenhuma senha serve, mas a conta não fica bloqueada para a chave.
  usermod -p '*' "$USUARIO"
  mkdir -p "$PASTA" /run/sshd "$(dirname "$REGRAS")"
  chmod 755 "$PASTA"
  [ -f "$CHAVES" ] || install -m 644 /dev/null "$CHAVES"

  if [ "$(cat "$REGRAS" 2> /dev/null)" != "$(regras)" ]; then
    local antes=
    [ ! -f "$REGRAS" ] || antes="$(cat "$REGRAS")"
    regras > "$REGRAS"
    chmod 644 "$REGRAS"
    if ! sshd -t || ! tem_regra "^permitopen $NUVEM\$" || ! tem_regra "^authorizedkeysfile $CHAVES\$"; then
      # O SSH de quem administra não pode parar por nossa causa.
      if [ -n "$antes" ]; then printf '%s\n' "$antes" > "$REGRAS"; else rm -f "$REGRAS"; fi
      falhar "o SSH deste servidor não aceitou as regras, e nada mudou nele. Confira se /etc/ssh/sshd_config tem a linha: Include /etc/ssh/sshd_config.d/*.conf"
    fi
    recarregar
  fi
  if tem_regra '^(allowusers|allowgroups) ' && ! tem_regra "^allowusers $USUARIO\$"; then
    echo "Aviso: o SSH deste servidor só aceita alguns usuários (AllowUsers ou AllowGroups). Inclua $USUARIO." >&2
  fi
}

# O comentário no fim de cada linha é o nome do computador.
sem() { awk -v nome="$1" '$NF != nome' "$CHAVES"; }
gravar() {
  local novo
  novo="$(mktemp "$PASTA/chaves.XXXXXX")"
  cat > "$novo"
  chmod 644 "$novo"
  mv "$novo" "$CHAVES"
}
conferir_nome() {
  [[ "$1" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$ ]] || falhar "nome inválido: use letras sem acento, números, ponto, - e _"
}

acao="${1:-}"
case "$acao" in
  autorizar) [ $# -ge 3 ] && [ $# -le 4 ] || { uso; exit 1; } ;;
  revogar) [ $# -eq 2 ] || { uso; exit 1; } ;;
  listar) [ $# -eq 1 ] || { uso; exit 1; } ;;
  *) uso; exit 1 ;;
esac
[ "$(id -u)" = 0 ] || falhar "rode com sudo na frente"
command -v sshd > /dev/null || falhar "este servidor não tem SSH. No Ubuntu: sudo apt install openssh-server"

case "$acao" in
  autorizar)
    nome="$2" chave="$3" identidade="${4:-}"
    conferir_nome "$nome"
    # Uma linha só, e nada além da chave: o resto viraria opção do SSH.
    [[ "$chave" =~ ^ssh-ed25519\ [A-Za-z0-9+/]{60,100}={0,2}$ ]] || falhar "chave inválida: copie o comando inteiro da janela do programa"
    ssh-keygen -lf - <<< "$chave" > /dev/null 2>&1 || falhar "chave inválida: copie o comando inteiro da janela do programa"
    if [ -n "$identidade" ]; then
      achou=
      for k in /etc/ssh/ssh_host_*_key.pub; do
        [ "$(ssh-keygen -lf "$k" | cut -d' ' -f2)" != "$identidade" ] || achou=1
      done
      [ -n "$achou" ] || falhar "o computador $nome chegou a outro servidor, e não a este. Confira o endereço no programa. Se estiver certo, alguém pode estar no meio do caminho: não autorize"
    fi
    preparar
    { sem "$nome"; printf 'restrict,port-forwarding,permitopen="%s" %s %s\n' "$NUVEM" "$chave" "$nome"; } | gravar
    echo "Pronto: $nome pode chegar à nuvem. Volte ao programa e clique em Entrar com o Google."
    ;;
  listar)
    [ -s "$CHAVES" ] || { echo 'Nenhum computador autorizado.'; exit 0; }
    awk '{ print $NF }' "$CHAVES"
    ;;
  revogar)
    conferir_nome "$2"
    [ -f "$CHAVES" ] && awk -v nome="$2" '$NF == nome { achou = 1 } END { exit !achou }' "$CHAVES" ||
      falhar "não há computador com o nome $2. Veja os nomes com: sudo bash scripts/acesso-ssh.sh listar"
    sem "$2" | gravar
    # Quem já estava dentro cai agora; os outros computadores voltam sozinhos em instantes.
    pkill -u "$USUARIO" || true
    echo "Pronto: $2 não chega mais à nuvem. Se o computador foi perdido, revogue também a senha de app dele, em Configurações."
    ;;
esac
