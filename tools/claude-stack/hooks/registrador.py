#!/usr/bin/env python3
"""Hook do claude-stack que registra a atividade para o painel.

Grava um evento por linha em .estado/eventos.jsonl (permissão 0600).
Sem rede. Segredos comuns são mascarados e textos longos são cortados.
Sempre termina com código 0 e não imprime nada, para nunca atrapalhar a sessão.
"""
import json
import os
import re
import sys
import time

RAIZ = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
EST = os.path.join(RAIZ, ".estado")
ARQ = os.path.join(EST, "eventos.jsonl")
LIMITE_BYTES = 20 * 1024 * 1024
MAX = 240

SEGREDOS = [
    re.compile(r"sk-(ant-|proj-)?[A-Za-z0-9_-]{16,}"),
    re.compile(r"gh[pousr]_[A-Za-z0-9]{20,}"),
    re.compile(r"github_pat_[A-Za-z0-9_]{20,}"),
    re.compile(r"AKIA[0-9A-Z]{16}"),
    re.compile(r"xox[abpr]-[A-Za-z0-9-]{10,}"),
    re.compile(r"eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}"),
    re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(-----END [A-Z ]*PRIVATE KEY-----|$)"),
    re.compile(r"(?i)((?:bearer|basic|token)\s+)[A-Za-z0-9._~+/=-]{8,}"),
    re.compile(r"(?i)((?:password|passwd|senha|secret|token|api[_-]?key|authorization)\s*[=:]\s*)(\"[^\"]*\"|'[^']*'|\S+)"),
]


def limpar(texto, limite=MAX):
    if texto is None:
        return ""
    s = str(texto)
    for padrao in SEGREDOS:
        if padrao.groups >= 1 and padrao.pattern.startswith("(?i)("):
            s = padrao.sub(lambda m: m.group(1) + "•••", s)
        else:
            s = padrao.sub("•••", s)
    s = s.replace("\r", " ")
    return s if len(s) <= limite else s[: limite - 1] + "…"


def resumo(ferramenta, e):
    if not isinstance(e, dict):
        return ""
    if ferramenta == "Bash":
        return limpar(e.get("command"))
    if ferramenta in ("Read", "Write", "Edit", "NotebookEdit", "MultiEdit"):
        return limpar(e.get("file_path") or e.get("notebook_path"))
    if ferramenta in ("Grep", "Glob"):
        alvo = e.get("path") or ""
        return limpar(f"{e.get('pattern', '')}  {alvo}".strip())
    if ferramenta in ("Agent", "Task"):
        tipo = e.get("subagent_type") or "agente"
        return limpar(f"[{tipo}] {e.get('description', '')}")
    if ferramenta == "Skill":
        return limpar(f"/{e.get('skill', '')} {e.get('args', '') or ''}".strip())
    if ferramenta == "WebFetch":
        return limpar(e.get("url"))
    if ferramenta == "WebSearch":
        return limpar(e.get("query"))
    if ferramenta == "TodoWrite":
        todos = e.get("todos") or []
        ativo = next((t.get("content") for t in todos if t.get("status") == "in_progress"), None)
        return limpar(ativo or f"{len(todos)} tarefas")
    for chave in ("description", "prompt", "query", "path", "url"):
        if e.get(chave):
            return limpar(e[chave])
    return ""


def deu_erro(resp):
    if isinstance(resp, dict):
        if resp.get("is_error") or resp.get("isError"):
            return True
        if resp.get("interrupted"):
            return True
        code = resp.get("exitCode", resp.get("exit_code"))
        return isinstance(code, int) and code != 0
    return False


def main():
    dados = json.load(sys.stdin)
    evento = dados.get("hook_event_name", "")
    ferramenta = dados.get("tool_name", "")
    cwd = dados.get("cwd") or ""
    reg = {
        "ts": round(time.time(), 3),
        "evento": evento,
        "sessao": dados.get("session_id", "")[:36],
        "projeto": os.path.basename(cwd.rstrip("/")) or "?",
        "cwd": cwd,
        "agente_id": dados.get("agent_id") or "",
        "agente_tipo": dados.get("agent_type") or "",
        "ferramenta": ferramenta,
        "resumo": resumo(ferramenta, dados.get("tool_input")),
    }
    if evento == "PostToolUse":
        reg["erro"] = deu_erro(dados.get("tool_response"))
    elif evento == "PostToolUseFailure":
        reg["erro"] = True
    elif evento == "UserPromptSubmit":
        reg["resumo"] = limpar(dados.get("prompt"), 160)
    elif evento == "SessionStart":
        reg["resumo"] = dados.get("source", "")
    elif evento in ("SubagentStop", "SubagentStart"):
        reg["resumo"] = limpar(dados.get("agent_type") or dados.get("subagent_type") or "")
    elif evento == "Notification":
        reg["resumo"] = limpar(dados.get("message"), 160)

    os.makedirs(EST, mode=0o700, exist_ok=True)
    try:
        if os.path.getsize(ARQ) > LIMITE_BYTES:
            os.replace(ARQ, ARQ + ".1")
    except OSError:
        pass
    fd = os.open(ARQ, os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o600)
    with os.fdopen(fd, "a", encoding="utf-8") as f:
        f.write(json.dumps(reg, ensure_ascii=False) + "\n")


if __name__ == "__main__":
    try:
        main()
    except Exception:
        pass
    sys.exit(0)
