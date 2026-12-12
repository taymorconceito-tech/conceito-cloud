#!/usr/bin/env bash
# Autoriza um e-mail a entrar (com o compose no ar):
#   bash scripts/criar-usuario.sh socio@exemplo.com "Nome do Sócio" [--admin]
# Para esquecer a conta Google vinculada a um e-mail:
#   bash scripts/criar-usuario.sh --desvincular socio@exemplo.com
# Para cortar o acesso de alguém na hora (os arquivos ficam), ou devolvê-lo:
#   bash scripts/criar-usuario.sh --desativar socio@exemplo.com
#   bash scripts/criar-usuario.sh --reativar socio@exemplo.com
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-}" in
  --desvincular | --desativar | --reativar) acao="${1#--}"; shift; set -- "$acao" "$@" ;;
  *) set -- criar "$@" ;;
esac
# No desenvolvimento o contêiner começa em /app, como na produção.
exec docker compose exec -T api node apps/api/dist/cli/usuario.js "$@"
