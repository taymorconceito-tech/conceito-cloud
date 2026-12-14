#!/usr/bin/env bash
# Gera o tailnet.aar usado pelo app. Precisa de Go, Java, SDK e NDK do Android; no GitHub Actions já estão lá.
set -euo pipefail
cd "$(dirname "$0")"
ferramentas=$(mktemp -d)
trap 'rm -rf "$ferramentas"' EXIT
GOBIN=$ferramentas go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
mkdir -p ../android/app/libs
# Só processadores de celular. As páginas de 16 KB são exigidas pelos Androids novos.
PATH=$ferramentas:$PATH gomobile bind -target=android/arm64,android/arm -androidapi 26 -javapkg cloud.conceito \
  -trimpath -ldflags '-s -w -extldflags=-Wl,-z,max-page-size=16384' -o ../android/app/libs/tailnet.aar .
ls -lh ../android/app/libs/tailnet.aar
