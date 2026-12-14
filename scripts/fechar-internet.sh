#!/usr/bin/env bash
# Fecha o servidor para conexões vindas da internet, menos o SSH, por IPv4 e IPv6. Em casa tudo continua,
# a não ser as portas escolhidas, que passam a abrir só por dentro do próprio servidor:
#   sudo bash scripts/fechar-internet.sh ligar [porta ...]    # ex.: ligar 5432 5433
#   sudo bash scripts/fechar-internet.sh estado
#   sudo bash scripts/fechar-internet.sh desligar
# É uma tabela à parte do nftables: não mexe nas regras do Docker, do Tailscale nem em outros serviços.
set -euo pipefail
PATH=$PATH:/usr/sbin:/sbin
REGRAS=/etc/conceito-nuvem/firewall.nft
SERVICO=/etc/systemd/system/conceito-firewall.service

falhar() {
  echo "Erro: $*" >&2
  exit 1
}
[ "$(id -u)" = 0 ] || falhar 'rode com sudo'

ligar() {
  local p portas='' ssh placas
  for p in "$@"; do
    [[ "$p" =~ ^[0-9]{1,5}$ ]] || falhar "porta inválida: $p"
    portas="${portas:+$portas, }$p"
  done
  command -v nft > /dev/null || falhar 'falta o nftables: apt-get install nftables'
  ssh="$(sshd -T 2> /dev/null | awk '$1 == "port" { print $2 }' | sort -un | paste -sd, -)"
  [ -n "$ssh" ] || falhar 'não achei a porta do SSH, e não vou fechar a porta de quem administra'
  # As placas de rede de verdade. As do Docker são pontes, e a do Tailscale não tem endereço físico.
  placas="$(for p in /sys/class/net/*; do [ ! -e "$p/device" ] || printf '"%s"\n' "${p##*/}"; done | paste -sd, -)"
  [ -n "$placas" ] || falhar 'não achei a placa de rede'
  mkdir -p "${REGRAS%/*}"
  {
    cat << FIM
# Criado por scripts/fechar-internet.sh da Conceito Cloud.
table inet conceito
delete table inet conceito
table inet conceito {
  chain entrada {
    # Antes do Docker, que desvia as portas dos contêineres sem passar pela entrada comum.
    type filter hook prerouting priority mangle; policy accept;
    ct state established,related accept
FIM
    [ -z "$portas" ] || cat << FIM
    iifname { $placas, "tailscale0" } tcp dport { $portas } reject with tcp reset
FIM
    cat << FIM
    iifname != { $placas } accept
    # A rede de casa. 100.64.0.0/10 fica de fora: é de outros clientes do provedor.
    ip saddr { 0.0.0.0, 10.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16 } accept
    ip6 saddr { ::, fc00::/7, fe80::/10 } accept
    tcp dport { $ssh } accept
    meta l4proto tcp reject with tcp reset
    meta l4proto udp drop
  }
}
FIM
  } > "$REGRAS.novo"
  nft -c -f "$REGRAS.novo" || falhar 'este sistema não aceitou as regras. Nada foi mudado'
  mv "$REGRAS.novo" "$REGRAS"
  cat > "$SERVICO" << FIM
[Unit]
Description=Conceito Cloud: fecha o servidor para a internet, menos o SSH
DefaultDependencies=no
Before=network-pre.target
Wants=network-pre.target
After=local-fs.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=$(command -v nft) -f $REGRAS
ExecStop=$(command -v nft) delete table inet conceito

[Install]
WantedBy=multi-user.target
FIM
  systemctl daemon-reload
  systemctl enable --quiet conceito-firewall
  systemctl restart conceito-firewall
  echo "Fechado para a internet, menos o SSH (porta $ssh).${portas:+ Só por dentro do servidor: $portas.}"
}

case "${1:-}" in
  ligar) shift; ligar "$@" ;;
  desligar)
    systemctl disable --quiet --now conceito-firewall 2> /dev/null || true
    echo 'As regras foram retiradas.'
    ;;
  estado) nft list table inet conceito 2> /dev/null || { echo 'Desligado: nada está sendo bloqueado.'; exit 1; } ;;
  *) sed -n '2,8s/^# \{0,1\}//p' "$0"; exit 2 ;;
esac
