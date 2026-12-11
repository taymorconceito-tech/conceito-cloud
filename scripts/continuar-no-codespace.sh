#!/usr/bin/env bash
# Prepara o Codespace para continuar a construção da Conceito Cloud com o Claude Code.
# Uso (no terminal do Codespace, na raiz do repositório):
#   bash scripts/continuar-no-codespace.sh
# Pode rodar de novo quando quiser: não sobrescreve nada que já exista.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

ok()    { printf '  \033[32mok\033[0m    %s\n' "$1"; }
falta() { printf '  \033[31mFALTA\033[0m %s\n' "$1"; FALTOU=1; }
aviso() { printf '  \033[33maviso\033[0m %s\n' "$1"; }
FALTOU=0

echo "== 1. Ferramentas"
for cmd in git node npm go docker claude; do
  if command -v "$cmd" >/dev/null 2>&1; then
    ok "$cmd: $("$cmd" --version 2>&1 | head -n1)"
  else
    falta "$cmd (recrie o Codespace: Ctrl+Shift+P > Codespaces: Rebuild Container)"
  fi
done
if command -v docker >/dev/null 2>&1; then
  if docker info >/dev/null 2>&1; then ok "Docker respondendo"
  else falta "Docker instalado mas parado (espere 1 minuto e rode o script de novo)"; fi
fi

echo "== 2. Git"
git fetch -q origin && git status -sb | head -n1
if [ -z "$(git config user.email || true)" ]; then
  aviso "git sem e-mail configurado; o Codespace normalmente usa o da sua conta do GitHub"
fi

echo "== 3. claude-stack (skills e scripts, de tools/claude-stack)"
if command -v python3 >/dev/null 2>&1; then
  bash tools/claude-stack/install.sh | sed 's/^/  /'
  python3 tools/claude-stack/bin/modo-auto --stack node "$PWD" | sed 's/^/  /' || aviso "modo-auto falhou; uso as permissões de reserva abaixo"
else
  aviso "python3 ausente: skills ligadas sem os scripts do claude-stack"
  mkdir -p "$HOME/.claude/skills"
  for d in tools/claude-stack/skills/*/; do ln -sfn "$PWD/$d" "$HOME/.claude/skills/$(basename "$d")"; done
fi

echo "== 3b. Permissões de reserva (só se o modo-auto não criou)"
# Substitui o 'modo construção' do claude-stack (que precisa de scripts locais do Windows).
# Libera, só neste projeto: editar arquivos, testes, build, git local, Docker Compose e HTTP em localhost.
# Continua pedindo: git push, instalar pacote novo pelo nome, sudo, internet.
mkdir -p .claude
if [ -f .claude/settings.local.json ]; then
  ok ".claude/settings.local.json já existe (mantido como está)"
else
  cat > .claude/settings.local.json <<'JSON'
{
  "permissions": {
    "defaultMode": "acceptEdits",
    "allow": [
      "Bash(npm install)",
      "Bash(npm ci)",
      "Bash(npm run:*)",
      "Bash(npm test:*)",
      "Bash(npm view:*)",
      "Bash(npm ls:*)",
      "Bash(npm audit:*)",
      "Bash(npx nest:*)",
      "Bash(npx tsc:*)",
      "Bash(npx jest:*)",
      "Bash(npx vitest:*)",
      "Bash(npx typeorm:*)",
      "Bash(npx eslint:*)",
      "Bash(npx prettier:*)",
      "Bash(npx vite:*)",
      "Bash(node:*)",
      "Bash(go build:*)",
      "Bash(go test:*)",
      "Bash(go vet:*)",
      "Bash(go run:*)",
      "Bash(go mod tidy)",
      "Bash(go mod download)",
      "Bash(go list:*)",
      "Bash(gofmt:*)",
      "Bash(docker compose:*)",
      "Bash(docker ps:*)",
      "Bash(docker logs:*)",
      "Bash(docker run --rm hello-world)",
      "Bash(git status:*)",
      "Bash(git diff:*)",
      "Bash(git log:*)",
      "Bash(git show:*)",
      "Bash(git add:*)",
      "Bash(git commit:*)",
      "Bash(git branch:*)",
      "Bash(git switch:*)",
      "Bash(git stash:*)",
      "Bash(curl -sS -i http://127.0.0.1:*)",
      "Bash(curl -sS -i http://localhost:*)",
      "Bash(mkdir:*)",
      "Bash(ls:*)",
      "Bash(cat:*)",
      "Bash(chmod +x:*)"
    ],
    "ask": [
      "Bash(git push:*)",
      "Bash(git reset:*)",
      "Bash(git clean:*)",
      "Bash(git checkout:*)",
      "Bash(sudo:*)",
      "Bash(rm -rf:*)",
      "WebFetch",
      "WebSearch"
    ]
  }
}
JSON
  ok ".claude/settings.local.json criado (fica fora do Git)"
fi

echo "== 4. Skills ligadas"
for d in tools/claude-stack/skills/*/; do
  s="$(basename "$d")"
  [ -f "$HOME/.claude/skills/$s/SKILL.md" ] && ok "/$s" || falta "/$s"
done

echo "== 5. Onde paramos"
sed -n '/^## Etapa atual/,/^## Etapas/p' docs/claude-stack/progresso.md | sed '$d' | sed 's/^/  /'

echo
if [ "$FALTOU" = 1 ]; then
  echo "Corrija os itens marcados com FALTA e rode o script de novo."
  exit 1
fi
cat <<'TXT'
Tudo pronto. Agora:
  1. Rode:  claude
  2. Faça login pelo navegador, se ele pedir.
  3. Cole a mensagem que está em CONTINUAR.md (seção "Mensagem para o Claude").
TXT
