#!/usr/bin/env python3
"""Hook PreToolUse do claude-stack.

Lê a chamada de ferramenta do Claude Code (JSON no stdin) e decide:
  - deny: comandos catastróficos (rm -rf /, mkfs, dd em disco, force-push na main,
          commit com assinatura de IA).
  - ask:  qualquer conexão de rede, push/PR/merge, instalação de pacotes,
          instalação de skill, agente ou plugin por fora do /verificar-skill e
          comandos destrutivos comuns.
  - nada: segue o fluxo normal de permissões do Claude Code.

Nunca devolve "allow": o hook só pode deixar as coisas mais restritas.
Se algo der errado ao ler a entrada, pede confirmação (falha fechada).

Variável opcional: CLAUDE_STACK_REDE=livre desliga só as confirmações de rede.

Modo construção (por projeto, ligado com bin/modo-auto): se existir
<projeto>/.claude/claude-stack-auto, deixa de perguntar só para o que é rotina
de desenvolvimento local:
  - HTTP só para 127.0.0.1/localhost;
  - instalar dependências a partir do manifesto (npm install, pip install -r ...),
    sem nomear pacotes novos;
  - npx de um binário já instalado em node_modules/.bin;
  - rm -r de caminhos relativos dentro do projeto (nunca .git, nunca com cd).
Bloqueios e o resto (push, pacotes novos, sudo, reset --hard...) não mudam.

Não é um sandbox; para bloqueio garantido use permissions.deny (ver SEGURANCA.md).
"""
import json
import os
import re
import sys

DENY = [
    (r"\brm\s+(-[a-zA-Z]*[rR][a-zA-Z]*\s+|--recursive\s+)+(-[a-zA-Z]+\s+)*(/|~|\$HOME|/\*|~/\*|\$HOME/\*)(\s|$|;|&|\|)",
     "rm recursivo na raiz ou na home"),
    (r"\bmkfs(\.\w+)?\b", "formatação de disco"),
    (r"\bdd\b[^\n]*\bof=/dev/(sd|nvme|hd|vd|xvd|disk)", "dd escrevendo direto no disco"),
    (r":\(\)\s*\{\s*:\|:&\s*\};:", "fork bomb"),
    (r"\bchmod\s+-R\s+0?777\s+/(\s|$)", "chmod 777 recursivo na raiz"),
    (r"\bgit\s+push\b[^\n]*(--force\b|-f\b|--force-with-lease\b)[^\n]*\b(main|master)\b",
     "force-push na branch principal"),
    (r"\bgit\s+push\b[^\n]*\+(main|master)\b", "force-push na branch principal"),
    (r"(?i)co-authored-by:\s*(claude|anthropic|chatgpt|openai|copilot|gemini)",
     "commit com assinatura de IA (regra: commits sem IA)"),
    (r"(?i)generated with \[?claude", "texto de assinatura de IA"),
]

REDE = [
    (r"\b(curl|wget|aria2c|httpie|http|xh)\s", "requisição HTTP"),
    (r"\b(ssh|scp|sftp|rsync\s+[^\n]*\w+@?[\w.-]+:)", "conexão remota"),
    (r"\b(nc|ncat|netcat|socat|telnet|ftp)\s", "conexão de rede bruta"),
    (r"\bgit\s+(push|pull|fetch|clone|ls-remote|submodule\s+update)\b", "git com remoto"),
    (r"\bgh\s+(pr|issue|release|repo|api|workflow|run)\b", "GitHub CLI"),
    (r"\b(npm|pnpm|yarn|bun)\s+(install|i|add|publish|update|upgrade|dlx|x)\b", "gerenciador de pacotes (baixa da internet)"),
    (r"\bnpx\s", "npx baixa e executa pacotes"),
    (r"\b(pip|pip3|uv|poetry|pipx)\s+(install|add|sync|download)\b", "pip baixa da internet"),
    (r"\b(apt|apt-get|dnf|yum|pacman|brew|snap)\s+(install|update|upgrade)\b", "gerenciador do sistema"),
    (r"\bdocker\s+(pull|push|login|run)\b", "docker com registry"),
    (r"\bngrok\b|\bcloudflared\b|\blocaltunnel\b", "túnel público"),
    (r"(fetch|axios|requests\.(get|post)|urllib|http\.client)[^\n]*https?://", "código chamando URL externa"),
]

# Instalar skill, agente ou plugin por fora do /verificar-skill.
PASTA_SKILL = r"\.claude/(skills|agents|plugins|commands)\b"
SKILL = [
    (r"\b(cp|mv|ln|rsync|install|unzip|tar|git\s+clone|ditto)\b[^\n;&|]*" + PASTA_SKILL, "escreve na pasta de skills do Claude"),
    (r"(>>?|\btee\b)\s*\S*" + PASTA_SKILL, "escreve na pasta de skills do Claude"),
    (r"\b(npx|bunx|pnpm\s+dlx)\s+(-\S+\s+)*(skills|claude-skills|add-skill|openskills)\b", "instalador de skills"),
    (r"\bclaude\s+(plugin|plugins|mcp)\s+(install|add|marketplace)\b|/plugin\s+(install|marketplace)\b", "instala plugin ou servidor MCP"),
]

DESTRUTIVO = [
    (r"\brm\s+(-[a-zA-Z]*[rRf][a-zA-Z]*\s+)+", "rm recursivo/forçado"),
    (r"\bgit\s+reset\s+--hard\b", "git reset --hard"),
    (r"\bgit\s+clean\s+-[a-zA-Z]*f", "git clean -f"),
    (r"\bgit\s+branch\s+-D\b", "apagar branch"),
    (r"\bgit\s+(checkout|restore)\s+(--\s+)?\.(\s|$)", "descartar alterações"),
    (r"\bgit\s+stash\s+(drop|clear)\b", "apagar stash"),
    (r"\bfind\b[^\n]*\s-delete\b", "find -delete"),
    (r"(?i)\b(drop\s+(table|database|schema)|truncate\s+table)\b", "SQL destrutivo"),
    (r"\bshutil\.rmtree\b|\bfs\.rm(Sync)?\([^\n]*recursive", "remoção recursiva via código"),
    (r"\bsudo\b", "sudo"),
    (r"\bcrontab\s+-r\b", "apagar crontab"),
]


# ---------- modo construção ----------

MARCA_AUTO = os.path.join(".claude", "claude-stack-auto")
SEP = r"(?=[;&|\n)]|$)"  # fim de um comando simples

URL_LOCAL = re.compile(r"https?://(?:127\.0\.0\.1|localhost|\[::1\])(?::\d+)?(?:[/?#][^\s'\"]*)?(?=[\s'\"]|$)")
TLD = r"(?:com|net|org|io|dev|br|app|co|ai|xyz|me|info|cloud|site|tech|gov|edu|us|uk|de|ru|cn)"
REMOTO = re.compile(
    r"://"                                            # qualquer outra URL
    r"|\b(?:\d{1,3}\.){3}\d{1,3}\b"                   # IP
    r"|(?:^|[\s'\"=@])(?:[a-z0-9-]+\.)+" + TLD + r"(?::\d+)?(?=[\s/'\":]|$)",  # domínio solto
    re.I)

INSTALA = re.compile(
    r"\b(?:(?:npm|pnpm|bun|yarn)\s+(?:install|i)"
    r"|(?:python3?\s+-m\s+)?pip3?\s+install|uv\s+pip\s+install|uv\s+sync|poetry\s+install)\b([^;&|\n]*)" + SEP)
FLAG_MANIFESTO = re.compile(r"^(-[\w-]+(=\S+)?|-r|-e|-c|\.|\S*requirements[\w.-]*\.txt|\S*constraints[\w.-]*\.txt|\.\[[\w,-]+\])$")
NPX = re.compile(r"\bnpx\s+(?:-[\w-]+\s+)*([@\w./-]+)")
RM = re.compile(r"\brm\s+((?:-[a-zA-Z]+\s+|--[\w-]+\s+)*)([^;&|\n]*)" + SEP)


def raiz_auto(cwd):
    """Pasta do projeto com o modo construção ligado, ou None. Nunca a própria home."""
    home = os.path.realpath(os.path.expanduser("~"))
    atual = os.path.realpath(cwd or os.getcwd())
    while True:
        if atual != home and os.path.isfile(os.path.join(atual, MARCA_AUTO)):
            return atual
        pai = os.path.dirname(atual)
        if pai == atual or atual == home:
            return None
        atual = pai


def so_local(cmd):
    """Toda URL do comando é local e não sobra nada parecido com endereço remoto."""
    if not URL_LOCAL.search(cmd):
        return False
    return not REMOTO.search(URL_LOCAL.sub(" ", cmd))


def instala_do_manifesto(cmd):
    achou = False
    for m in INSTALA.finditer(cmd):
        achou = True
        args = m.group(1).split()
        for i, a in enumerate(args):
            if FLAG_MANIFESTO.match(a):
                continue
            if i > 0 and args[i - 1] in ("-r", "-c") and not a.startswith("-"):
                continue  # arquivo de requirements com outro nome
            return False
    return achou


def npx_local(cmd, raiz):
    """Todo npx do comando chama um binário que já está em node_modules/.bin."""
    nomes = NPX.findall(cmd)
    for n in nomes:
        n = n.split("/")[-1]           # @escopo/pacote -> pacote
        n = n.split("@")[0] or n       # pacote@versão -> pacote
        if not re.fullmatch(r"[\w.-]+", n) or not os.path.isfile(os.path.join(raiz, "node_modules", ".bin", n)):
            return False
    return bool(nomes)


def cds_no_projeto(cmd, raiz):
    """Todo cd do comando fica dentro do projeto."""
    alvos = re.findall(r"\b(?:cd|pushd)\s+([^\s;&|]+)", cmd)
    if len(alvos) != len(re.findall(r"\b(?:cd|pushd)\b", cmd)):
        return False  # cd sem destino vai para a home
    for a in alvos:
        a = a.strip("'\"")
        if "$" in a or "`" in a or a.startswith("~") or ".." in a.split("/"):
            return False
        if a.startswith("/") and not (a == raiz or a.startswith(raiz + os.sep)):
            return False
    return True


def na_pasta_temporaria(alvo):
    """Dentro da pasta temporária de sessão do Claude Code neste usuário."""
    base = f"/tmp/claude-{os.getuid()}/"
    return alvo.startswith(base) and len(alvo) > len(base) and ".." not in alvo.split("/") and "$" not in alvo


def sql_so_de_teste(cmd):
    """Todo comando SQL destrutivo é DROP DATABASE de um banco de QA ou teste."""
    todos = re.findall(r"(?i)\b(?:drop\s+(?:table|database|schema)|truncate\s+table)\b", cmd)
    teste = re.findall(r"(?i)\bdrop\s+database\s+(?:if\s+exists\s+)?[\"']?\w*(?:_qa|_test|qa_|test_)\w*", cmd)
    return bool(todos) and len(todos) == len(teste)


def rm_seguro(cmd, raiz, cwd):
    """rm -r só de caminhos relativos dentro do projeto."""
    if not cds_no_projeto(cmd, raiz):
        return False
    base = os.path.realpath(cwd or raiz)
    if not (base == raiz or base.startswith(raiz + os.sep)):
        return False
    alvos_todos = []
    for m in RM.finditer(cmd):
        alvos = m.group(2).split()
        if not alvos:
            return False
        alvos_todos += alvos
    if not alvos_todos:
        return False
    for a in alvos_todos:
        a = a.strip("'\"")
        if na_pasta_temporaria(a):
            continue
        if (not a or a.startswith(("/", "~", "-")) or "$" in a or "`" in a or ".." in a.split("/")
                or a in (".", "./", "*", "./*") or a.split("/")[0] in (".git", ".claude")):
            return False
    return True


def relaxar(motivo_tipo, motivo, cmd, raiz, cwd):
    """True se, no modo construção, este achado é rotina e não precisa de pergunta."""
    if motivo_tipo == "rede":
        if motivo in ("requisição HTTP", "código chamando URL externa"):
            return so_local(cmd)
        if motivo in ("gerenciador de pacotes (baixa da internet)", "pip baixa da internet"):
            return instala_do_manifesto(cmd)
        if motivo == "npx baixa e executa pacotes":
            return npx_local(cmd, raiz)
        return False
    if motivo_tipo == "destrutivo":
        if motivo == "SQL destrutivo":
            return sql_so_de_teste(cmd)
        return motivo == "rm recursivo/forçado" and rm_seguro(cmd, raiz, cwd)
    return False


def decidir(tool, entrada, cwd=None):
    if tool in ("WebFetch", "WebSearch"):
        if os.environ.get("CLAUDE_STACK_REDE") == "livre":
            return None
        return ("ask", f"{tool} acessa a internet")
    if tool != "Bash":
        return None
    cmd = str(entrada.get("command", ""))
    for padrao, motivo in DENY:
        if re.search(padrao, cmd):
            return ("deny", f"Bloqueado: {motivo}")
    for padrao, motivo in SKILL:
        if re.search(padrao, cmd):
            return ("ask", f"Instalação de skill: {motivo}. Antes de instalar, rode /verificar-skill "
                           "(quarentena, varredura e veredito); skill de terceiros entra por terceiros/ e install.sh")
    raiz = raiz_auto(cwd)
    if os.environ.get("CLAUDE_STACK_REDE") != "livre":
        for padrao, motivo in REDE:
            if re.search(padrao, cmd) and not (raiz and relaxar("rede", motivo, cmd, raiz, cwd)):
                return ("ask", f"Conexão externa: {motivo}")
    for padrao, motivo in DESTRUTIVO:
        if re.search(padrao, cmd) and not (raiz and relaxar("destrutivo", motivo, cmd, raiz, cwd)):
            return ("ask", f"Comando destrutivo: {motivo}")
    return None


def responder(decisao, motivo):
    print(json.dumps({
        "hookSpecificOutput": {
            "hookEventName": "PreToolUse",
            "permissionDecision": decisao,
            "permissionDecisionReason": f"[claude-stack] {motivo}",
        }
    }))


def main():
    try:
        dados = json.load(sys.stdin)
        resultado = decidir(dados.get("tool_name", ""), dados.get("tool_input") or {}, dados.get("cwd"))
    except Exception as erro:  # falha fechada
        responder("ask", f"guarda não conseguiu analisar o comando ({erro.__class__.__name__})")
        return
    if resultado:
        responder(*resultado)


if __name__ == "__main__":
    main()
