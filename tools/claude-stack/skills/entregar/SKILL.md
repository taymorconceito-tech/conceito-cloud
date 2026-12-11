---
name: entregar
description: "Prepara uma entrega: roda testes, revisa o diff, atualiza docs e faz commit local sem assinatura de IA. Push e PR só com confirmação explícita. Use quando o usuário diz entregar, ship, finalizar ou commitar."
---

# /entregar: do código pronto ao commit

## Passos

1. **Estado:** `git status`, branch atual e diff. Se estiver na `main`/`master`, sugira criar um branch antes.
2. **Testes:** rode a suíte local. Se algo falhar, pare e mostre. Não enfraqueça nem pule testes para passar.
3. **Revisão rápida** do diff (mesmos critérios do `/revisar`). Bloqueie em itens críticos ou altos.
4. **Cobertura:** comportamento novo sem teste? Proponha o teste e escreva-o com um sim (dentro de um desenvolvimento já autorizado, escreva sem perguntar).
5. **Docs:** README, CHANGELOG ou docs afetados pela mudança. Atualize o que ficou desatualizado.
6. **Commit local:**
   - Mensagem no padrão do repositório (veja `git log --oneline -10`).
   - **Sem** `Co-Authored-By`, sem "Generated with" e sem qualquer assinatura de IA.
   - Adicione arquivos pelo nome. Nunca use `git add -A` sem revisar o que entra (evite `.env`, chaves, builds).
7. **Push / PR:** **pergunte**. Só faça se o usuário confirmar nesta conversa. Nunca use force-push.

## Resumo final

Testes antes e depois, o que foi revisado, o hash do commit e o que ficou pendente.

## Regras do claude-stack (valem sempre)

- Tudo roda local. Não use WebFetch, WebSearch nem MCPs externos, e não envie código, diffs ou dados para serviços de terceiros.
- Não faça push, PR, merge, deploy ou publicação sem o usuário pedir explicitamente nesta conversa.
- Commits sem assinatura de IA: nunca adicione `Co-Authored-By`, "Generated with" ou similares.
- Não instale pacotes nem baixe nada sem perguntar antes.
- Salve artefatos em `docs/claude-stack/` dentro do projeto atual.
- Quando a decisão for do usuário, pergunte e recomende uma opção.
