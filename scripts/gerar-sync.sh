#!/usr/bin/env bash
# Gera o programa de sincronização para Windows em sync/dist/conceito-sync.exe.
set -euo pipefail
cd "$(dirname "$0")/../sync"

versao="$(git log -1 --format=%cd --date=format:%Y.%m.%d)-$(git rev-parse --short HEAD)"
# Só o que entra no programa conta: um rascunho na documentação não muda a versão.
[ -z "$(git status --porcelain .)" ] || versao="$versao+alterado"

mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X conceito-cloud/sync/internal/nuvem.Versao=$versao" \
  -o dist/conceito-sync.exe ./cmd/conceito-sync

(cd dist && sha256sum conceito-sync.exe | tee conceito-sync.exe.sha256)
echo "Versão $versao em sync/dist/conceito-sync.exe"
