---
name: cacar-bugs
description: "Caçador de bugs: uma varredura que roda as verificações do projeto, revisa o que mudou desde a última passada, investiga uma área do código por vez, sobe a aplicação em localhost e registra os bugs confirmados num backlog, sem alterar código. Feita para rodar de tempos em tempos (/loop ou bin/cacar-bugs no cron). Use quando o usuário pede para caçar bugs, varrer o projeto atrás de bugs ou vigiar o código."
---

# /cacar-bugs: uma varredura atrás de bugs

Cada execução é **uma passada** curta e autônoma. Ela é feita para repetir: pela sessão (`/loop 2h /cacar-bugs`) ou
sem sessão aberta (`bin/cacar-bugs <projeto>` no cron). Pode haver outras sessões programando no mesmo repositório ao
mesmo tempo.

**Lei de ferro: só observa.** Não edita nem cria código, testes ou configuração. Não faz commit, stash, checkout,
reset ou migração. Não instala nada. Os únicos arquivos que escreve ficam em `docs/claude-stack/bugs/`. Corrigir é
trabalho de outra sessão, com `/investigar`.

**Não pergunte nada.** Pode estar rodando sem ninguém olhando. O que for negado ou não der para fazer vai para
"não verificado" no relatório, e a passada continua.

## Estado

`docs/claude-stack/bugs/estado.json` (crie se não existir):

```json
{ "ultimaPassada": "2026-11-08T20:00:00-03:00", "ultimoCommit": "<sha>", "proximaArea": 0, "areas": ["backend/src/auth", "..."] }
```

- `areas`: na primeira passada, liste as pastas de código do projeto (módulos do backend, páginas e hooks do
  frontend, scripts), do mais arriscado para o menos: autenticação, dinheiro e orçamento, dados pessoais, integrações
  externas, jobs agendados, o resto.
- `proximaArea`: índice da área da investigação profunda desta passada. Ande uma posição por passada, em rodízio.

## Passos

### 1. Mecânico (sempre)

Descubra os comandos no `package.json`, `Makefile`, `pyproject` ou README, e no CLAUDE.md do projeto (versão do Node,
PATH). Rode, em cada pacote do projeto:
- typecheck;
- lint;
- testes de unidade.

**Testes de integração** usam o banco de teste, que outra sessão pode estar resetando. Rode só se nenhum outro
processo de teste estiver rodando (`pgrep -af vitest`, `pgrep -af pytest`, `pgrep -af jest`). Se houver, anote "pulado:
outra suíte rodando".

Uma falha só vira bug depois de repetida uma vez (teste instável é anotado como **instável**, não como bug). Uma falha
num arquivo que outra sessão está editando agora (aparece em `git status` como modificado ou novo) é **trabalho em
andamento**: anote e não abra bug.

### 2. O que mudou desde a última passada

`git log --oneline <ultimoCommit>..HEAD` e `git diff <ultimoCommit>..HEAD`. Na primeira passada, use os últimos 5
commits. Leia o diff **e** o código ao redor (chamadores, tipos, testes). Procure, nesta ordem:
- lógica invertida, off-by-one, null/undefined, erro engolido, `await` faltando, condição de corrida;
- contrato quebrado entre backend e frontend (campo renomeado, enum novo não tratado, rota mudada);
- migração faltando ou incompatível com dados antigos;
- autorização faltando numa rota nova, dado pessoal em log ou resposta;
- comportamento novo sem teste.

Não revise as mudanças não commitadas: são de outra sessão em andamento.

### 3. Uma área a fundo

Pegue `areas[proximaArea]` e leia essa área como quem quer quebrá-la:
- entradas vazias, duplicadas, enormes e com Unicode;
- concorrência: dois cliques, dois usuários, job agendado rodando junto;
- rede ou serviço externo falhando, timeouts, fuso horário e virada de dia ou mês;
- limites e cotas;
- caminhos de erro que nenhum teste exercita.

Limite: uns 15 arquivos por passada. Rode só o que já existe. Para um teste novo, descreva o teste no relatório em vez
de criar o arquivo.

### 4. A aplicação rodando

Depois das verificações, exercite a aplicação de verdade em localhost:
1. Veja se ela já está no ar: o projeto pode rodar em Docker (`docker compose ps`, portas publicadas em `docker ps`)
   ou nativo (portas do README ou do `.env.example`). Teste com `curl -sS -i http://127.0.0.1:<porta>/...`. Em Docker,
   os logs do servidor saem de `docker logs --since 10m <container>`.
2. Se não estiver, prefira o caminho de dev do README que não mexe no banco de dev. Suba em segundo plano com os comandos do próprio projeto (por exemplo `npm run start:dev`) e espere
   o health responder (até 60 s). Guarde o PID. Nunca suba nada apontando para banco ou serviço de produção.
3. Exercite as rotas e telas da área desta passada e as das mudanças do passo 2:
   - API com `curl` (status, corpo, erros, entrada inválida);
   - frontend com Playwright, se o projeto já tiver.
   Olhe os logs do servidor atrás de exceções e avisos novos.
4. **Pare só o que você subiu** (o PID guardado). O que já estava no ar continua como estava.

Se subir falhar, isso é um achado: registre com a saída do comando.

### 5. Confirme cada achado

Antes de registrar, tente provar que é falso positivo. Fica só o que tem:
- **arquivo:linha**;
- **cenário concreto**: entrada ou estado, resultado esperado e resultado obtido;
- **evidência**: saída de comando, resposta HTTP, log, ou o trecho de código que garante o erro.

Classifique como **confirmado** (reproduzido ou garantido pela leitura) ou **provável** (falta um dado para
reproduzir). O que não se sustenta é descartado.

### 6. Registre

**A fonte é `docs/claude-stack/bugs/backlog.json`.** Um app pode mostrar esse arquivo (no Scalex, a aba Admin >
Backlog lê esse arquivo), então mantenha o formato exato abaixo, em JSON válido, com os valores em português dos campos
fixos:

```json
{
  "version": 1,
  "lastPass": { "at": "2026-11-09T09:04:00-03:00", "commit": "191db4c", "area": "backend/src/auth",
                "summary": "1 novo, 0 revistos, 0 resolvidos", "skipped": ["integração: outra suíte rodando"] },
  "bugs": [
    { "id": "BUG-0007", "severity": "alto", "confidence": "confirmado", "status": "aberto",
      "title": "Uma frase curta com o sintoma",
      "where": "backend/src/x/y.ts:42",
      "scenario": "entrada ou estado, esperado e obtido",
      "evidence": "saída de comando, resposta HTTP, log ou trecho de código",
      "suggestion": "correção e teste sugeridos",
      "seen": ["2026-11-08T20:00:00-03:00", "2026-11-09T10:00:00-03:00"],
      "resolvedBy": null }
  ]
}
```

- `severity`: `critico | alto | medio | baixo`. `confidence`: `confirmado | provavel`. `status`: `aberto | resolvido`.
- `id` no formato `BUG-0001`, sequencial, nunca reaproveitado. Cada texto com até 4.000 caracteres (título até 300).
  Datas em ISO 8601 com fuso.
- `lastPass` descreve só a passada atual (substitua a anterior).
- Valide o JSON depois de escrever (por exemplo `python3 -m json.tool docs/claude-stack/bugs/backlog.json`). Um
  arquivo quebrado deixa a aba vazia.

Depois **gere `docs/claude-stack/bugs/backlog.md` a partir do JSON**, para leitura no editor, um item por bug:

```markdown
## BUG-0007 · alto · confirmado · aberto · Uma frase curta com o sintoma
- Onde: backend/src/x/y.ts:42
- Cenário: ...
- Evidência: ...
- Sugestão de correção e de teste: ...
- Visto em: 2026-11-08 20:00, 2026-11-09 10:00
```

- **Sem duplicata:** antes de criar um item, procure no JSON pelo mesmo arquivo e sintoma. Se já existe, só acrescente
  a data em `seen`.
- **Fechou sozinho:** um item aberto que não se reproduz mais (corrigido por outra sessão) muda para `resolvido`, com
  o commit que resolveu em `resolvedBy`, se der para achar.
- **Gravidade:**
  - crítico: perda de dados, segurança, app fora do ar;
  - alto: funcionalidade principal quebrada;
  - médio: caso de borda real;
  - baixo: cosmético ou improvável.

Em seguida:
- acrescente a passada em `docs/claude-stack/bugs/passadas.md`: data, commit, área, o que rodou, o que foi pulado e por
  quê, e quantos bugs foram novos, revistos e resolvidos;
- atualize `estado.json` (`ultimaPassada`, `ultimoCommit` = `git rev-parse HEAD`, `proximaArea` + 1).

## Saída

Termine com 3 a 6 linhas:
- quantos bugs novos, com o mais grave em uma frase;
- quantos foram revistos e quantos resolvidos;
- o que não deu para verificar.

Sem nada novo, diga "Nada novo nesta passada" e a área que foi investigada.

## Regras do claude-stack (valem sempre)

- Tudo roda local. Não use WebFetch, WebSearch nem MCPs externos, e não envie código, diffs ou dados para serviços de terceiros.
- Não faça push, PR, merge, deploy ou publicação sem o usuário pedir explicitamente nesta conversa.
- Commits sem assinatura de IA: nunca adicione `Co-Authored-By`, "Generated with" ou similares.
- Não instale pacotes nem baixe nada sem perguntar antes.
- Salve artefatos em `docs/claude-stack/` dentro do projeto atual.
- Quando a decisão for do usuário, pergunte e recomende uma opção. **Nesta skill, não pergunte:** registre a decisão
  pendente no relatório da passada.
