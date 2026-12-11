#!/usr/bin/env bash
# Cria o .env a partir do .env.example e preenche os segredos vazios com valores aleatórios.
# Pode rodar de novo: nunca troca um valor já preenchido.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077

[ -f .env ] || cp .env.example .env
chmod 600 .env

for nome in POSTGRES_PASSWORD; do
  if grep -q "^${nome}=.\+" .env; then
    echo "  $nome: mantido"
    continue
  fi
  valor="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
  if grep -q "^${nome}=" .env; then
    sed -i "s|^${nome}=.*|${nome}=${valor}|" .env
  else
    printf '%s=%s\n' "$nome" "$valor" >> .env
  fi
  echo "  $nome: gerado"
done
mkdir -p dados
echo "Pronto: .env"
