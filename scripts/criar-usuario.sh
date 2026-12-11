#!/usr/bin/env bash
# Autoriza um e-mail a entrar (com o compose no ar):
#   bash scripts/criar-usuario.sh socio@exemplo.com "Nome do Sócio" [--admin]
# Para esquecer a conta Google vinculada a um e-mail:
#   bash scripts/criar-usuario.sh --desvincular socio@exemplo.com
set -euo pipefail
cd "$(dirname "$0")/.."
if [ "${1:-}" = "--desvincular" ]; then shift; set -- desvincular "$@"; else set -- criar "$@"; fi
# No desenvolvimento o contêiner começa em /app, como na produção.
exec docker compose exec -T api node apps/api/dist/cli/usuario.js "$@"
