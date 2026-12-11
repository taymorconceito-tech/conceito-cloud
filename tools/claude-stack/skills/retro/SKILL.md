---
name: retro
description: "Retrospectiva a partir do histórico git local: o que foi entregue, ritmo, hotspots e aprendizados. Use quando o usuário pede retro, resumo da semana ou balanço do trabalho."
---

# /retro: retrospectiva local

## Passos

1. **Período:** padrão de 7 dias, ou o que o usuário pedir.
2. **Dados, só com git local:**
   - `git log --since=<data> --no-merges --format="%h %ad %an %s" --date=short`
   - `git log --since=<data> --numstat` para linhas por arquivo
   - arquivos mais alterados (hotspots) e commits de fix e revert
   - testes adicionados ou alterados no período
3. **Análise:**
   - o que foi entregue, agrupado por tema;
   - ritmo por dia e por pessoa, se houver mais de uma;
   - hotspots e por que podem ser risco (muitas mudanças + poucos testes);
   - proporção de correções sobre features;
   - débitos que apareceram (TODO/FIXME novos).
4. **Três coisas para continuar, três para mudar e uma experiência para a próxima semana.**

Salve em `docs/claude-stack/retro-AAAA-MM-DD.md`.

## Regras do claude-stack (valem sempre)

- Tudo roda local. Não use WebFetch, WebSearch nem MCPs externos, e não envie código, diffs ou dados para serviços de terceiros.
- Não faça push, PR, merge, deploy ou publicação sem o usuário pedir explicitamente nesta conversa.
- Commits sem assinatura de IA: nunca adicione `Co-Authored-By`, "Generated with" ou similares.
- Não instale pacotes nem baixe nada sem perguntar antes.
- Salve artefatos em `docs/claude-stack/` dentro do projeto atual.
- Quando a decisão for do usuário, pergunte e recomende uma opção.
