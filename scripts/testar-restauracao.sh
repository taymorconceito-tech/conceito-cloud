#!/usr/bin/env bash
# Prova que o último backup serve: restaura o banco num PostgreSQL temporário e confere o hash de
# cada arquivo. Não toca nos dados em uso. O serviço de backup já faz isto sozinho uma vez por mês.
set -euo pipefail
cd "$(dirname "$0")/.."
docker compose run --rm backup testar
