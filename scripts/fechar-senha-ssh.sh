#!/usr/bin/env bash
# Desliga o login por senha do SSH para quem vem da internet. De dentro da rede a senha continua
# valendo, para ninguém ficar trancado do lado de fora do próprio servidor.
#   bash scripts/fechar-senha-ssh.sh
set -euo pipefail
PATH=$PATH:/usr/sbin:/sbin
REGRAS=/etc/ssh/sshd_config.d/05-conceito-sem-senha.conf
REDE_LOCAL=127.0.0.0/8,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,::1/128,fc00::/7,fe80::/10
# Com o Tailscale no servidor, estes endereços são os aparelhos dele. Sem ele, são de qualquer um.
[ ! -e /sys/class/net/tailscale0 ] || REDE_LOCAL+=,100.64.0.0/10
SUDO=
[ "$(id -u)" = 0 ] || SUDO=sudo

# O que vale para uma pessoa comum que chega deste endereço.
senha_vale() {
  local r
  r="$($SUDO sshd -T -C "user=$(id -un),host=x,addr=$1,laddr=192.168.0.2,lport=22")" || return 2
  grep -qE '^(passwordauthentication|kbdinteractiveauthentication) yes$' <<< "$r"
}

$SUDO mkdir -p /run/sshd
if ! senha_vale 203.0.113.1; then
  echo 'O SSH já não aceita senha vinda da internet.'
  exit 0
fi
# Quem está entrando agora pela internet, com senha, perderia o acesso.
origem="${SSH_CONNECTION:-}"
origem="${origem%% *}"
if [ -n "$origem" ] && [[ ! "$origem" =~ ^(127\.|10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|::1$|f[cd]|fe80:) ]] && [ ! -s "$HOME/.ssh/authorized_keys" ]; then
  echo 'ATENÇÃO: você entrou pela internet e não tem chave SSH neste servidor. Deixei o login por senha'
  echo 'como estava, para você não ficar trancado do lado de fora. Ponha a sua chave com ssh-copy-id e rode:'
  echo "   bash $0"
  exit 0
fi
$SUDO tee "$REGRAS" > /dev/null << FIM
# Criado por scripts/fechar-senha-ssh.sh da Conceito Cloud: senha só de dentro da rede.
Match Address *,!${REDE_LOCAL//,/,!}
    PasswordAuthentication no
    KbdInteractiveAuthentication no
FIM
$SUDO chmod 644 "$REGRAS"
if ! $SUDO sshd -t || senha_vale 203.0.113.1 || senha_vale 2001:db8::1 || ! senha_vale 192.168.0.10; then
  $SUDO rm -f "$REGRAS"
  echo 'ATENÇÃO: não consegui fechar o login por senha do SSH, e nada mudou nele. Antes de liberar a porta' >&2
  echo 'no roteador, siga o guia de instalação, "Usar de qualquer lugar".' >&2
  exit 0
fi
$SUDO systemctl reload ssh 2> /dev/null || $SUDO pkill -HUP -o -x sshd || true
echo 'O SSH só aceita senha de dentro da rede. Da internet, só com chave.'
