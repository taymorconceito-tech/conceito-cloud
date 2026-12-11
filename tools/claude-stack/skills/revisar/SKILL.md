---
name: revisar
description: "Code review do diff atual (ou de um branch) procurando bugs que passam no CI mas quebram em produção. Use quando o usuário pede review, revisão de código ou antes de commitar."
---

# /revisar: code review local

## Escopo

- Sem argumento: `git diff` + `git diff --staged` + arquivos novos não rastreados.
- Com um branch: `git diff <base>...HEAD`, sendo a base `main` ou `master`.
- Rode somente comandos git locais. Não busque nada no remoto.

## Como revisar

1. Leia o diff **e** o código ao redor de cada trecho (chamadores, testes, tipos). Bugs moram nas bordas.
2. Procure, nesta ordem:
   - **Correção:** lógica invertida, off-by-one, null/undefined, erro engolido, estado compartilhado, condição de corrida, transação faltando.
   - **Segurança:** SQL/comando/path injection, XSS, segredos no código ou em logs, autorização faltando, dados pessoais expostos.
   - **Contratos:** mudança de API, schema ou formato sem migração; compatibilidade com dados antigos.
   - **Listas sem paginação:** lista sem paginação no servidor (limite fixo, "mostrar mais" só no
     cliente, consulta sem limit/offset). Gravidade alta.
   - **Testes:** comportamento novo sem teste; teste enfraquecido, pulado ou com timeout aumentado (aponte cada um pelo nome).
   - **Simplicidade:** código duplicado ou superconstruído. É só sugestão e nunca bloqueia.
3. **Verifique cada achado** antes de reportar: aponte o arquivo:linha, o cenário concreto que quebra e por quê. Descarte o que não conseguir sustentar.

## Saída

Uma lista ordenada por gravidade (crítico, alto, médio, baixo). Para cada item: arquivo:linha, problema, cenário e correção sugerida.

Depois pergunte: "Corrijo os itens óbvios agora?" Só altere código com um sim. Rode os testes locais depois de cada correção.

**Dentro de um desenvolvimento já autorizado** (`dev-auto inicio` ativo ou Fase 2 do `/criar`): corrija críticos, altos e médios óbvios sem perguntar e siga para a próxima etapa. Push, deploy e ações externas continuam exigindo pedido explícito.

## Regras do claude-stack (valem sempre)

- Tudo roda local. Não use WebFetch, WebSearch nem MCPs externos, e não envie código, diffs ou dados para serviços de terceiros.
- Não faça push, PR, merge, deploy ou publicação sem o usuário pedir explicitamente nesta conversa.
- Commits sem assinatura de IA: nunca adicione `Co-Authored-By`, "Generated with" ou similares.
- Não instale pacotes nem baixe nada sem perguntar antes.
- Salve artefatos em `docs/claude-stack/` dentro do projeto atual.
- Quando a decisão for do usuário, pergunte e recomende uma opção.
