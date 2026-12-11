#!/usr/bin/env bash
# Instalador do claude-stack. Tudo local: não baixa nada e não usa sudo.
#
#   ./install.sh               liga as skills em ~/.claude/skills (symlinks), as próprias e as de terceiros
#                              (terceiros/skills), e os agentes de terceiros em ~/.claude/agents. Uma skill de
#                              terceiros só é ligada depois de aprovada pelo /verificar-skill (bin/verificar-skill)
#   ./install.sh --hooks       + registra os hooks em ~/.claude/settings.json (com backup)
#   ./install.sh --cron        + agenda a verificação semanal do gstack no crontab
#   ./install.sh --cacar-bugs <projeto> ["<cron>"]   agenda o /cacar-bugs nesse projeto (padrão: dias úteis, 9h a 21h, de 3 em 3 h)
#   ./install.sh --sem-cacar-bugs <projeto>          tira esse agendamento
#   ./install.sh --status      mostra o que está instalado
#   ./install.sh --desinstalar remove skills, hooks e cron do claude-stack
set -euo pipefail
umask 077

RAIZ="$(cd "$(dirname "$0")" && pwd)"
CLAUDE="$HOME/.claude"
LINK="$CLAUDE/claude-stack"
SKILLS="$CLAUDE/skills"
AGENTES="$CLAUDE/agents"
SETTINGS="$CLAUDE/settings.json"
CRON_TAG="# claude-stack: verificar-gstack"
BUGS_TAG="# claude-stack: cacar-bugs"
BUGS_CRON_PADRAO="0 9-21/3 * * 1-5"

ligar_skills() {
  mkdir -p "$SKILLS"
  if [ -L "$LINK" ] || [ ! -e "$LINK" ]; then
    ln -sfn "$RAIZ" "$LINK"
  else
    echo "ERRO: $LINK existe e não é um symlink do claude-stack. Nada foi alterado." >&2; exit 1
  fi
  # As próprias primeiro: uma skill de terceiro nunca toma o nome de uma do claude-stack.
  for grupo in skills terceiros/skills; do
    [ "$grupo" = "terceiros/skills" ] && [ -d "$RAIZ/$grupo" ] && echo "Skills de terceiros:"
    for dir in "$RAIZ/$grupo"/*/; do
      [ -d "$dir" ] || continue
      nome="$(basename "$dir")"
      alvo="$SKILLS/$nome"
      if [ -e "$alvo" ] && [ ! -L "$alvo" ]; then
        echo "  pulei /$nome: já existe uma skill sua com esse nome em $alvo"; continue
      fi
      if [ -L "$alvo" ] && [[ "$(readlink "$alvo")" != "$LINK/$grupo/"* ]]; then
        echo "  pulei /$nome: $alvo aponta para outro lugar"; continue
      fi
      # Skill de terceiros só é ligada com a verificação de segurança aprovada para o conteúdo atual.
      if [ "$grupo" = "terceiros/skills" ]; then
        if ! estado="$(python3 -I "$RAIZ/bin/verificar-skill" conferir "${dir%/}" 2>/dev/null)"; then
          [ -L "$alvo" ] && rm "$alvo"
          echo "  NÃO liguei /$nome: ${estado:-não verificada}. Rode /verificar-skill nela."; continue
        fi
      fi
      ln -sfn "$LINK/$grupo/$nome" "$alvo"
      echo "  /$nome"
    done
  done
  # Skill que saiu do claude-stack ou foi para terceiros/desligadas: tira o symlink que ficou sem destino.
  for alvo in "$SKILLS"/*; do
    [ -L "$alvo" ] && [ ! -e "$alvo" ] || continue
    case "$(readlink "$alvo")" in
      "$LINK/skills/"*|"$LINK/terceiros/skills/"*) rm "$alvo"; echo "  tirei /$(basename "$alvo"): não está mais ligada" ;;
    esac
  done
  # Agentes de terceiros: um symlink por arquivo, sem tocar em agente seu.
  if compgen -G "$RAIZ/terceiros/agents/*.md" >/dev/null; then
    mkdir -p "$AGENTES"; echo "Agentes de terceiros:"
    for arq in "$RAIZ"/terceiros/agents/*.md; do
      nome="$(basename "$arq")"
      alvo="$AGENTES/$nome"
      if [ -e "$alvo" ] && [ ! -L "$alvo" ]; then
        echo "  pulei $nome: já existe um agente seu com esse nome em $alvo"; continue
      fi
      if [ -L "$alvo" ] && [[ "$(readlink "$alvo")" != "$LINK/terceiros/agents/"* ]]; then
        echo "  pulei $nome: $alvo aponta para outro lugar"; continue
      fi
      ln -sfn "$LINK/terceiros/agents/$nome" "$alvo"
      echo "  ${nome%.md}"
    done
  fi
  chmod +x "$RAIZ"/bin/* "$RAIZ"/hooks/*.py
}

hooks() { # $1 = instalar | remover
  python3 -I - "$1" "$SETTINGS" "$LINK" <<'PY'
import json, os, shutil, sys, time
acao, arq, link = sys.argv[1], sys.argv[2], sys.argv[3]
MARCA = "claude-stack/hooks/"
def cmd(nome): return f'python3 "{link}/hooks/{nome}"'
NOVOS = {
    "PreToolUse": [{"matcher": "Bash|WebFetch|WebSearch", "hooks": [{"type": "command", "command": cmd("guarda.py"), "timeout": 5}]},
                   {"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3}]}],
    "PostToolUse": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3}]}],
    "PostToolUseFailure": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3}]}],
    "UserPromptSubmit": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3},
                                    {"type": "command", "command": cmd("continuar.py"), "timeout": 5}]}],
    "Stop": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3},
                        {"type": "command", "command": cmd("continuar.py"), "timeout": 5}]}],
    "SubagentStart": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3}]}],
    "SubagentStop": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3}]}],
    "Notification": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3}]}],
    "SessionStart": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3},
                                {"type": "command", "command": cmd("lembrete.py"), "timeout": 3}]}],
    "SessionEnd": [{"hooks": [{"type": "command", "command": cmd("registrador.py"), "timeout": 3}]}],
}
dados = {}
if os.path.exists(arq):
    try:
        with open(arq) as f: dados = json.load(f)
    except ValueError:
        sys.exit(f"ERRO: {arq} não é JSON válido. Corrija antes; nada foi alterado.")
    backup = f"{arq}.bak-claude-stack-{time.strftime('%Y%m%d-%H%M%S')}"
    shutil.copy2(arq, backup)
    print(f"  backup: {backup}")
h = dados.setdefault("hooks", {})
# remove entradas antigas do claude-stack (idempotente)
for ev in list(h):
    grupos = []
    for g in h[ev]:
        g = dict(g); g["hooks"] = [x for x in g.get("hooks", []) if MARCA not in x.get("command", "")]
        if g["hooks"]: grupos.append(g)
    if grupos: h[ev] = grupos
    else: del h[ev]
if acao == "instalar":
    for ev, grupos in NOVOS.items():
        h.setdefault(ev, []).extend(grupos)
if not h: dados.pop("hooks", None)
tmp = arq + ".tmp-claude-stack"
with open(tmp, "w") as f: json.dump(dados, f, indent=2, ensure_ascii=False); f.write("\n")
os.chmod(tmp, 0o600); os.replace(tmp, arq)
print("  hooks " + ("registrados" if acao == "instalar" else "removidos"))
PY
}

cron() { # $1 = instalar | remover
  command -v crontab >/dev/null || { echo "  crontab não encontrado; pulei."; return; }
  if [ "$1" = "remover" ] && ! crontab -l 2>/dev/null | grep -qF "$CRON_TAG"; then
    return  # nada do claude-stack no crontab: não toca nele
  fi
  atual="$(crontab -l 2>/dev/null | grep -v -F "$CRON_TAG" || true)"
  if [ "$1" = "instalar" ]; then
    printf '%s\n%s\n' "$atual" "0 9 * * 1 \"$LINK/bin/verificar-gstack\" >/dev/null 2>&1 $CRON_TAG" | sed '/^$/d' | crontab -
    echo "  cron: toda segunda às 09:00"
  else
    printf '%s\n' "$atual" | sed '/^$/d' | crontab - 2>/dev/null || true
    echo "  cron removido"
  fi
}

cacar_bugs() { # $1 = instalar | remover | remover-todos, $2 = projeto, $3 = horário cron
  command -v crontab >/dev/null || { echo "  crontab não encontrado; pulei."; return; }
  crontab -l 2>/dev/null | grep -qF "$BUGS_TAG" || [ "$1" = "instalar" ] || return 0
  local proj="" tag="$BUGS_TAG"
  if [ "$1" != "remover-todos" ]; then
    [ -d "${2:-}/.git" ] || { echo "ERRO: informe a pasta de um repositório git." >&2; exit 1; }
    proj="$(cd "$2" && pwd)"; tag="$BUGS_TAG $proj"
  fi
  # Tira a linha desse projeto (ou todas as do cacar-bugs) e mantém o resto do crontab.
  atual="$(crontab -l 2>/dev/null | awk -v t="$tag" 'index($0, t) == 0' || true)"
  if [ "$1" = "instalar" ]; then
    local quando="${3:-$BUGS_CRON_PADRAO}"
    printf '%s\n%s\n' "$atual" "$quando \"$LINK/bin/cacar-bugs\" \"$proj\" >/dev/null 2>&1 $tag" | sed '/^$/d' | crontab -
    echo "  cron: /cacar-bugs em $proj ($quando); log em $LINK/.estado/cacar-bugs-$(basename "$proj").log"
  else
    printf '%s\n' "$atual" | sed '/^$/d' | crontab - 2>/dev/null || true
    echo "  cron do cacar-bugs removido${proj:+ de $proj}"
  fi
}

status() {
  echo "Raiz: $RAIZ"
  [ -L "$LINK" ] && echo "Link: $LINK -> $(readlink "$LINK")" || echo "Link: não instalado"
  echo "Skills:"; for d in "$RAIZ"/skills/*/; do n="$(basename "$d")"; [ -L "$SKILLS/$n" ] && echo "  /$n ok" || echo "  /$n -"; done
  echo "Skills de terceiros:"; for d in "$RAIZ"/terceiros/skills/*/; do [ -d "$d" ] || continue; n="$(basename "$d")"
    v="$(python3 -I "$RAIZ/bin/verificar-skill" conferir "${d%/}" 2>/dev/null || true)"
    [ -L "$SKILLS/$n" ] && [[ "$(readlink "$SKILLS/$n")" == "$LINK/terceiros/skills/"* ]] && echo "  /$n ok, $v" || echo "  /$n -, $v"; done
  for d in "$RAIZ"/terceiros/desligadas/*/; do [ -d "$d" ] && echo "  /$(basename "$d") desligada"; done
  echo "Agentes de terceiros:"; for a in "$RAIZ"/terceiros/agents/*.md; do [ -f "$a" ] || continue; n="$(basename "$a")"
    [ -L "$AGENTES/$n" ] && echo "  ${n%.md} ok" || echo "  ${n%.md} -"; done
  printf "Hooks: "; grep -c "claude-stack/hooks/" "$SETTINGS" 2>/dev/null || echo 0
  printf "Cron: "; crontab -l 2>/dev/null | grep -F "$CRON_TAG" >/dev/null && echo ok || echo -
  echo "Caçador de bugs:"; crontab -l 2>/dev/null | grep -F "$BUGS_TAG" | sed "s|$BUGS_TAG ||; s|^|  |" || echo "  -"
  "$RAIZ/bin/verificar-gstack" --status
}

case "${1:-}" in
  ""|--hooks|--cron)
    echo "Skills:"; ligar_skills
    for a in "$@"; do
      [ "$a" = "--hooks" ] && { echo "Hooks:"; hooks instalar; }
      [ "$a" = "--cron" ] && { echo "Cron:"; cron instalar; }
    done
    echo "Pronto. Abra uma sessão nova do Claude Code para carregar as skills." ;;
  --cacar-bugs)
    echo "Skills:"; ligar_skills
    echo "Cron:"; cacar_bugs instalar "${2:-}" "${3:-}" ;;
  --sem-cacar-bugs) cacar_bugs remover "${2:-}" ;;
  --status) status ;;
  --desinstalar)
    echo "Removendo:"
    for g in skills terceiros/skills; do for d in "$RAIZ/$g"/*/; do [ -d "$d" ] || continue; n="$(basename "$d")"; a="$SKILLS/$n"
      [ -L "$a" ] && [[ "$(readlink "$a")" == "$LINK/$g/"* ]] && rm "$a" && echo "  /$n"; done; done
    for f in "$RAIZ"/terceiros/agents/*.md; do [ -f "$f" ] || continue; n="$(basename "$f")"; a="$AGENTES/$n"
      [ -L "$a" ] && [[ "$(readlink "$a")" == "$LINK/terceiros/agents/"* ]] && rm "$a" && echo "  agente ${n%.md}"; done
    [ -f "$SETTINGS" ] && hooks remover
    cron remover
    cacar_bugs remover-todos
    [ -L "$LINK" ] && rm "$LINK"
    echo "Feito. A pasta $RAIZ e os dados em .estado/ continuam; apague à mão se quiser." ;;
  *) sed -n '2,12p' "$0"; exit 1 ;;
esac
