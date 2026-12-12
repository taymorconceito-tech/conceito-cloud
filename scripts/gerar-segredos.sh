#!/usr/bin/env bash
# Cria o .env a partir do .env.example e preenche os segredos vazios com valores aleatórios.
# Pode rodar de novo: nunca troca um valor já preenchido.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077

[ -f .env ] || cp .env.example .env
chmod 600 .env

avisar=
for nome in POSTGRES_PASSWORD BACKUP_SENHA; do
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
  [ "$nome" != BACKUP_SENHA ] || avisar=1
done
mkdir -p dados
echo "Pronto: .env"
if [ -n "$avisar" ]; then
  echo
  echo 'IMPORTANTE: anote a senha do backup fora deste computador (no gerenciador de senhas).'
  echo 'Sem ela, se este computador quebrar, o backup não abre. Para vê-la:  grep BACKUP_SENHA .env'
fi
