---
name: testar
description: "QA local: roda a suíte de testes, exercita a aplicação em localhost (API, CLI, jobs) e reporta bugs com reprodução. Use quando o usuário pede para testar, fazer QA ou validar uma mudança."
---

# /testar: QA local

Só alvos locais: `localhost`, `127.0.0.1` ou comandos do próprio projeto. Se o usuário der uma URL externa, avise que esta skill é local e pergunte antes de qualquer acesso.

## Passos

1. **Descubra como o projeto testa**: package.json, Makefile, pyproject, pytest.ini, README. Rode a suíte existente e registre o resultado.
2. **Mapeie o que mudou** (`git diff --stat`) e monte um roteiro do que exercitar: caminho feliz, erros de entrada, limites, permissões.
3. **Exercite de verdade**:
   - API: `curl -sS -i http://127.0.0.1:<porta>/...` (opções depois da URL; é o formato que o modo construção libera sem perguntar), com status, corpo e erros.
   - CLI: rode com entradas válidas, inválidas e vazias.
   - Jobs e scripts: rode com dados de teste numa cópia, nunca nos dados reais.
4. **Para cada bug**: passos de reprodução, esperado, obtido e evidência (saída do comando).
5. Pergunte se deve corrigir. Com um sim: escreva um teste que falha, corrija, rode de novo e mostre a evidência. **Dentro de um desenvolvimento já autorizado** (`dev-auto inicio` ativo ou Fase 2 do `/criar`), corrija sem perguntar e siga.

## Relatório

Salve em `docs/claude-stack/qa-AAAA-MM-DD.md`: o que foi testado, o que passou, os bugs encontrados e o que não deu para testar (e por quê).

## Regras do claude-stack (valem sempre)

- Tudo roda local. Não use WebFetch, WebSearch nem MCPs externos, e não envie código, diffs ou dados para serviços de terceiros.
- Não faça push, PR, merge, deploy ou publicação sem o usuário pedir explicitamente nesta conversa.
- Commits sem assinatura de IA: nunca adicione `Co-Authored-By`, "Generated with" ou similares.
- Não instale pacotes nem baixe nada sem perguntar antes.
- Salve artefatos em `docs/claude-stack/` dentro do projeto atual.
- Quando a decisão for do usuário, pergunte e recomende uma opção.
