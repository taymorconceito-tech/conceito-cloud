#!/usr/bin/env bash
# Pela internet, o SSH só aceita o usuário do túnel, que não tem terminal e só alcança a nuvem. Quem
# administra o servidor entra de dentro da rede ou pelo Tailscale.
#   sudo bash scripts/so-app-na-internet.sh            # liga
#   sudo bash scripts/so-app-na-internet.sh desligar
set -euo pipefail
PATH=$PATH:/usr/sbin:/sbin
REGRAS=/etc/ssh/sshd_config.d/04-conceito-so-app.conf
REDE_LOCAL=127.0.0.0/8,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,::1/128,fc00::/7,fe80::/10
# Com o Tailscale no servidor, estes endereços são os aparelhos dele. Sem ele, são de qualquer um.
[ ! -e /sys/class/net/tailscale0 ] || REDE_LOCAL+=,100.64.0.0/10

falhar() {
  echo "Erro: $*" >&2
  exit 1
}
[ "$(id -u)" = 0 ] || falhar 'rode com sudo'

recarregar() { systemctl reload ssh 2> /dev/null || pkill -HUP -o -x sshd || true; }
# Quem pode entrar vindo deste endereço. Vazio: qualquer usuário.
quem_entra() { sshd -T -C "user=root,host=x,addr=$1,laddr=192.168.0.2,lport=22" | awk '$1 == "allowusers" { print $2 }'; }

mkdir -p /run/sshd
case "${1:-ligar}" in
  ligar)
    id conceito-nuvem > /dev/null 2>&1 || falhar 'falta o usuário do túnel: rode antes scripts/acesso-ssh.sh'
    cat > "$REGRAS" << FIM
# Criado por scripts/so-app-na-internet.sh da Conceito Cloud.
Match Address *,!${REDE_LOCAL//,/,!}
    AllowUsers conceito-nuvem
FIM
    chmod 644 "$REGRAS"
    if ! sshd -t || [ "$(quem_entra 203.0.113.1)" != conceito-nuvem ] || [ "$(quem_entra 2001:db8::1)" != conceito-nuvem ] ||
      [ "$(quem_entra 192.168.0.10)" = conceito-nuvem ]; then
      rm -f "$REGRAS"
      falhar 'o SSH deste servidor não aceitou a regra, e nada mudou nele'
    fi
    recarregar
    echo 'Pela internet, o SSH só aceita o app. Para administrar, entre de dentro da rede ou pelo Tailscale.'
    ;;
  desligar)
    rm -f "$REGRAS"
    recarregar
    echo 'O SSH voltou a aceitar qualquer usuário pela internet.'
    ;;
  *) falhar 'use: ligar ou desligar' ;;
esac
