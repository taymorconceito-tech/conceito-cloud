#!/usr/bin/env bash
# Instala sozinho, uma vez por dia, só as correções de segurança do Debian. Não reinicia o servidor, e
# não mexe no Docker, no Tailscale nem nos pacotes do Raspberry Pi.
#   sudo bash scripts/ligar-atualizacoes.sh
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo 'Erro: rode com sudo' >&2; exit 1; }
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -y -q --no-install-recommends unattended-upgrades
cat > /etc/apt/apt.conf.d/52conceito-atualizacoes << 'FIM'
// Criado por scripts/ligar-atualizacoes.sh da Conceito Cloud.
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
#clear Unattended-Upgrade::Origins-Pattern;
Unattended-Upgrade::Origins-Pattern { "origin=Debian,codename=${distro_codename}-security,label=Debian-Security"; };
Unattended-Upgrade::Automatic-Reboot "false";
FIM
unattended-upgrade --dry-run > /dev/null # confere a configuração; demora alguns minutos
echo 'As correções de segurança entram sozinhas, uma vez por dia.'
