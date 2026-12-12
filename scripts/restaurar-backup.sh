#!/usr/bin/env bash
# Põe o último backup no lugar, numa instalação nova: pasta de dados e banco precisam estar vazios.
# Antes: BACKUP_SENHA (a que foi anotada fora do servidor), BACKUP_DIR e DATA_DIR certos no .env.
set -euo pipefail
cd "$(dirname "$0")/.."

echo 'Parando os serviços...'
docker compose stop api web backup funil 2> /dev/null || docker compose stop
docker compose up -d --wait db
docker compose run --rm restaurar || {
  echo >&2
  echo 'NÃO restaurou (o motivo está acima). Os serviços ficaram parados; para subir:  docker compose up -d' >&2
  exit 1
}
echo
echo 'Pronto. Para subir tudo:  docker compose up -d'
