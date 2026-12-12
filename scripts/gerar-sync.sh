#!/usr/bin/env bash
# Gera o instalador da sincronização para Windows em sync/dist/ConceitoCloud-Instalador.exe.
# É o próprio programa: aberto fora do lugar dele, oferece a instalação.
set -euo pipefail
cd "$(dirname "$0")/../sync"

versao="$(git log -1 --format=%cd --date=format:%Y.%m.%d)-$(git rev-parse --short HEAD)"
# Só o que entra no programa conta: um rascunho na documentação não muda a versão.
[ -z "$(git status --porcelain .)" ] || versao="$versao+alterado"

instalador=ConceitoCloud-Instalador.exe
mkdir -p dist
# O compilador junta sozinho o .syso da pasta do programa.
go run ./cmd/gerar-recursos cmd/conceito-sync/recursos_windows_amd64.syso
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -H windowsgui -X conceito-cloud/sync/internal/nuvem.Versao=$versao" \
  -o "dist/$instalador" ./cmd/conceito-sync

(cd dist && sha256sum "$instalador" | tee "$instalador.sha256")
echo "Versão $versao em sync/dist/$instalador"
