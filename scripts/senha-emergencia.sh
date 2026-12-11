#!/usr/bin/env bash
# Pede a senha de emergência e mostra a linha para colar no .env. A senha não fica no histórico.
set -euo pipefail
cd "$(dirname "$0")/.."
read -rsp "Senha de emergência (14 caracteres ou mais): " senha; echo
read -rsp "Repita: " outra; echo
[ "$senha" = "$outra" ] || { echo "As senhas são diferentes" >&2; exit 1; }
printf '%s' "$senha" | docker compose exec -T api node apps/api/dist/cli/senha-emergencia.js
echo "Cole a linha acima no .env e rode: docker compose up -d"
