---
name: verificar-gstack
description: "Verifica novidades no repositório garrytan/gstack para usar como referência, sem executar nada dele, e sugere o que vale adaptar ao claude-stack. Use quando o usuário pede para verificar o gstack ou quando o lembrete aparecer."
---

# /verificar-gstack: o que há de novo na referência

Esta é a **única** skill do claude-stack que acessa a internet, e o único acesso é um `git fetch` de `github.com/garrytan/gstack` para um espelho local de leitura.

## Passos

1. Rode o script e confirme o acesso quando o hook perguntar:
   ```bash
   ~/.claude/claude-stack/bin/verificar-gstack
   ```
   Ele imprime `RELATORIO: <caminho>` ou "Nada novo".
2. Leia o relatório gerado. Para entender uma skill nova ou alterada, leia os arquivos em `~/.claude/claude-stack/upstream/gstack/<skill>/` (SKILL.md.tmpl e sections/).
3. **Nunca execute nada do espelho**: nada de `./setup`, scripts de `bin/`, `bun`, `npm` ou hooks. Só leitura.
4. **Análise de segurança das mudanças:** examine a seção "Sinais de alerta" e os arquivos sensíveis alterados. Diga se apareceu algo novo de rede, telemetria, auto-update ou execução remota.
5. **Sugestões:** liste o que vale trazer para o claude-stack (ideias de método, perguntas, checklists), com o caminho da skill local que mudaria. Lembre que no claude-stack tudo deve ser local, sem preâmbulo de rede e sem assinatura de IA.
6. **Não altere** as skills do claude-stack sem o usuário aprovar cada sugestão.

Para apenas consultar a última verificação, sem rede: `~/.claude/claude-stack/bin/verificar-gstack --status`.

## Regras do claude-stack (valem sempre)

- Tudo roda local. Não use WebFetch, WebSearch nem MCPs externos, e não envie código, diffs ou dados para serviços de terceiros.
- Não faça push, PR, merge, deploy ou publicação sem o usuário pedir explicitamente nesta conversa.
- Commits sem assinatura de IA: nunca adicione `Co-Authored-By`, "Generated with" ou similares.
- Não instale pacotes nem baixe nada sem perguntar antes.
- Salve artefatos em `docs/claude-stack/` dentro do projeto atual.
- Quando a decisão for do usuário, pergunte e recomende uma opção.
