#!/usr/bin/env python3
"""Hook SessionStart do claude-stack.

Sem rede. Só lê a data da última verificação do gstack e, se passou do
intervalo (padrão 7 dias), coloca um lembrete de uma linha no contexto.
"""
import os
import sys
import time

RAIZ = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ARQ = os.path.join(RAIZ, ".estado", "ultima-verificacao")
DIAS = int(os.environ.get("CLAUDE_STACK_LEMBRETE_DIAS", "7"))


def main():
    try:
        with open(ARQ) as f:
            ultima = int(f.read().strip() or 0)
    except (OSError, ValueError):
        ultima = 0
    dias = (time.time() - ultima) / 86400
    if dias >= DIAS:
        quando = "nunca" if ultima == 0 else f"há {int(dias)} dias"
        print(f"[claude-stack] O repositório gstack foi verificado {quando}. "
              f"Quando for conveniente, sugira ao usuário rodar /verificar-gstack.")


if __name__ == "__main__":
    try:
        main()
    except Exception:
        pass
    sys.exit(0)
