#!/usr/bin/env python3
"""Hook do claude-stack: mantém o desenvolvimento autorizado andando até o fim.

Stop: se a sessão rodou `dev-auto inicio` e ainda não rodou `fim` ou `bloqueio`,
      devolve o Claude ao trabalho em vez de encerrar o turno.
UserPromptSubmit: num projeto em modo construção, lembra que um "pode"/"continua"
      autoriza seguir até o fim.

Solta a parada se o usuário pedir para parar ou se o Claude parar duas vezes seguidas
sem usar nenhuma ferramenta (evita laço). Qualquer erro aqui deixa a sessão seguir normal.
"""
import json
import os
import re
import sys

AQUI = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, AQUI)
from guarda import raiz_auto  # noqa: E402

EST = os.path.join(os.path.dirname(AQUI), ".estado")
MAX_RETOMADAS = 200
CMD = re.compile(r"^\s*\S*dev-auto\s+(inicio|fim|bloqueio)\b")
FERRAMENTA = re.compile(r'"type":\s*"tool_use"')
PARAR = re.compile(r"(?i)^\s*(para|pare|parar|pausa|pausar|espera|espere|stop|cancela|cancelar)\b")
APROVA = re.compile(r"(?i)^\s*(sim|ok|pode|continua|continue|segue|siga|prossiga|vai|manda|bora|faz|faça|faca"
                    r"|aprovado|aprovo|desenvolve|desenvolva|implementa|implemente)\b")
BIN = "~/.claude/claude-stack/bin/dev-auto"


def texto_usuario(conteudo):
    if isinstance(conteudo, str):
        return conteudo.strip()
    if isinstance(conteudo, list):
        return " ".join(b.get("text", "") for b in conteudo
                        if isinstance(b, dict) and b.get("type") == "text").strip()
    return ""


def ler_sessao(caminho):
    """(estado do dev-auto, número de ferramentas usadas, usuário pediu para parar)."""
    estado, ferramentas, parar = None, 0, False
    with open(caminho, encoding="utf-8", errors="ignore") as f:
        for linha in f:
            if '"isSidechain":true' in linha.replace(" ", ""):
                continue
            ferramentas += len(FERRAMENTA.findall(linha))
            if "dev-auto" not in linha and '"user"' not in linha:
                continue
            try:
                e = json.loads(linha)
            except ValueError:
                continue
            msg = e.get("message") or {}
            conteudo = msg.get("content") if isinstance(msg, dict) else None
            if e.get("type") == "user" and not e.get("isMeta"):
                t = texto_usuario(conteudo)
                if t and not t.startswith(("<", "[claude-stack]", "Stop hook")) and estado == "inicio":
                    parar = bool(PARAR.match(t))
            elif e.get("type") == "assistant" and isinstance(conteudo, list):
                for b in conteudo:
                    if isinstance(b, dict) and b.get("type") == "tool_use" and b.get("name") == "Bash":
                        m = CMD.match(str((b.get("input") or {}).get("command", "")))
                        if m:
                            estado, parar = m.group(1), False
    return estado, ferramentas, parar


def ao_parar(dados):
    if not raiz_auto(dados.get("cwd")):
        return
    estado, ferramentas, parar = ler_sessao(dados["transcript_path"])
    if estado != "inicio" or parar:
        return
    sessao = re.sub(r"[^\w-]", "", str(dados.get("session_id", "x")))[:64]
    arq = os.path.join(EST, f"continuar-{sessao}.json")
    try:
        with open(arq) as f:
            ant = json.load(f)
    except (OSError, ValueError):
        ant = {}
    if ant.get("retomadas", 0) >= MAX_RETOMADAS or (ant and ferramentas <= ant.get("ferramentas", -1)):
        return  # parou de novo sem fazer nada: deixa parar
    os.makedirs(EST, mode=0o700, exist_ok=True)
    fd = os.open(arq, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w") as f:
        json.dump({"ferramentas": ferramentas, "retomadas": ant.get("retomadas", 0) + 1}, f)
    print(json.dumps({"decision": "block", "reason": (
        "[claude-stack] O usuário já autorizou este desenvolvimento. Não pergunte se pode continuar: faça a "
        "próxima etapa agora. Decisão menor: escolha a opção mais simples, anote e siga. Se um item travar, "
        f"registre como pendência e avance nos outros. Terminou tudo: rode `{BIN} fim` e faça o resumo. "
        f"Só o usuário pode resolver e nada mais pode avançar: rode `{BIN} bloqueio \"motivo\"` e explique.")},
        ensure_ascii=False))


def ao_receber(dados):
    if raiz_auto(dados.get("cwd")) and APROVA.match(str(dados.get("prompt", ""))):
        print(f"[claude-stack] Modo construção: se esta mensagem aprova desenvolvimento, correção ou plano, rode "
              f"`{BIN} inicio \"objetivo\"` e siga até concluir o que foi aprovado, com testes e revisão, sem "
              f"perguntar entre etapas. Ao concluir, rode `{BIN} fim`. Commit só se o pedido ou o fluxo incluir; "
              "push, deploy e ações externas só com pedido explícito do usuário.")


if __name__ == "__main__":
    try:
        entrada = json.load(sys.stdin)
        if entrada.get("hook_event_name") == "Stop":
            ao_parar(entrada)
        elif entrada.get("hook_event_name") == "UserPromptSubmit":
            ao_receber(entrada)
    except Exception:
        pass
    sys.exit(0)
