# claude-stack

Skills para o Claude Code inspiradas no [gstack](https://github.com/garrytan/gstack), reescritas para rodar **na sua máquina**: sem telemetria, sem auto-update, sem enviar código para outros serviços e sem assinatura de IA nos commits. Isso vale para as skills próprias; as de terceiros em `terceiros/` têm exceções listadas no SEGURANCA.md. `/ideia`, `/plano`, `/investigar` e a fase de design do `/criar` podem pesquisar na internet com consultas genéricas, sem dados do projeto (veja [SEGURANCA.md](SEGURANCA.md)). Inclui um painel HTML local que mostra, ao vivo, o que cada sessão, agente e skill está fazendo.

## Instalar

```bash
cd ~/projects/git-repo/claude-stack
./install.sh --hooks          # skills + hooks (guarda, painel, lembrete)
./install.sh --hooks --cron   # idem + verificação semanal do gstack no crontab
./install.sh --status         # o que está instalado
./install.sh --desinstalar    # remove tudo o que o instalador colocou
```

O instalador:
- cria o link `~/.claude/claude-stack` para esta pasta;
- cria um symlink por skill em `~/.claude/skills/` e não sobrescreve uma skill sua com o mesmo nome;
- com `--hooks`, faz backup do `~/.claude/settings.json` e acrescenta os hooks sem mexer nos que já existem;
- não baixa nada e não usa sudo.

Abra uma sessão nova do Claude Code depois de instalar.

## Skills

| Skill | O que faz |
|---|---|
| `/criar` | Cria uma aplicação do zero. Primeiro discute com você o design doc, as decisões de arquitetura (ADRs) e o plano; depois implementa, testa, audita, revisa e faz commit local sozinha |
| `/ideia` | Seis perguntas sobre a dor real, reenquadramento, três abordagens e um design doc |
| `/plano` | Revisão de engenharia: arquitetura, fluxo de dados, bordas, segurança, testes e rollback |
| `/revisar` | Code review do diff procurando bugs de produção, com evidência arquivo:linha |
| `/investigar` | Debug de causa raiz: reproduzir, formular hipóteses, testar e corrigir com teste |
| `/testar` | QA local: suíte, API em localhost, CLI e jobs, com relatório de bugs |
| `/seguranca` | Auditoria estática OWASP + STRIDE sem ferramentas online |
| `/entregar` | Testes, revisão, docs e commit local sem assinatura de IA; push só com confirmação |
| `/retro` | Retrospectiva a partir do git local |
| `/verificar-gstack` | Mostra o que mudou no gstack e sugere o que adaptar, sem executar nada dele |
| `/verificar-skill` | Verificação de segurança de uma skill, plugin, agente ou MCP de terceiros antes de instalar: quarentena, varredura, leitura e veredito. Roda sempre que for instalar uma |
| `/cacar-bugs` | Uma varredura atrás de bugs: verificações, revisão do que mudou, uma área a fundo e o app em localhost. Só registra em `docs/claude-stack/bugs/`, sem mexer no código. Feita para repetir (veja abaixo) |

Os artefatos (design docs, planos, relatórios) ficam em `docs/claude-stack/` do projeto em que você estiver.

## Skills de terceiros

O instalador também liga, em todos os projetos, as skills de outros autores guardadas em `terceiros/skills/`, mas só
as aprovadas pelo `/verificar-skill` para o conteúdo atual (`./install.sh --status` mostra o estado de cada uma). Hoje
há duas: `/last30days`, que pesquisa o que se fala de um tema nos últimos 30 dias e serve de apoio ao `/ideia`, e
`/security-audit` (Cloudflare), o método de análise do `/verificar-skill` e do `/seguranca`. Origem, versão e o que ficou de fora: [terceiros/README.md](terceiros/README.md). O que ela
faz fora da máquina: [SEGURANCA.md](SEGURANCA.md).

## Guia

```bash
~/.claude/claude-stack/bin/guia             # resumo no terminal + abre o guia HTML
~/.claude/claude-stack/bin/guia --texto     # só o resumo no terminal
~/.claude/claude-stack/bin/guia --sem-abrir # só gera .estado/guia.html
```

Lê o estado real da instalação (skills, hooks registrados, regras do `guarda`, aliases) e gera uma página local, sem nada da internet.

## Modo construção (menos pedidos de autorização)

```bash
cd ~/projects/minha-app
~/.claude/claude-stack/bin/modo-auto                 # liga; detecta a stack pelos arquivos
~/.claude/claude-stack/bin/modo-auto --stack python  # ou informe: python, node, go, rust
~/.claude/claude-stack/bin/modo-auto --status
~/.claude/claude-stack/bin/modo-auto --desligar      # desfaz só o que ele acrescentou
```

Vale só para o projeto e para sessões do Claude Code abertas nessa pasta. O `/criar` liga sozinho ao fim da Fase 1, com a sua aprovação.

| Sem pedir | Continua pedindo | Continua bloqueado |
|---|---|---|
| Editar arquivos, testes, build, lint, git local (add, commit, branch) | `git push`, PR, qualquer remoto | Tudo o que o `guarda` bloqueia |
| Comandos da stack (python, pytest, npm run, go test, cargo...) | Instalar pacote novo pelo nome (`npm install x`) | |
| `curl` só para 127.0.0.1/localhost | Internet (curl externo, WebFetch, WebSearch) | |
| Instalar pelo manifesto (`npm install`, `pip install -r`) | `sudo`, `git reset --hard`, `git clean -f` | |
| `npx` de binário já instalado; `rm -r` de caminhos relativos no projeto | `rm -r` fora do projeto, com `..`, `~`, `$` ou em `.git` | |

Como funciona: grava `.claude/settings.local.json` (edição sem pedir + lista de comandos liberados) e `.claude/claude-stack-auto` (avisa o `guarda`), e coloca os dois no `.gitignore`.

## Desenvolver até o fim

Num projeto em modo construção, quando você aprova um desenvolvimento ("pode", "continua", "segue") ou o `/criar` entra na Fase 2, o Claude registra `bin/dev-auto inicio "objetivo"` e não encerra o turno para perguntar. O hook `continuar.py` o devolve ao trabalho até ele rodar:

- `dev-auto fim`: terminou;
- `dev-auto bloqueio "motivo"`: só você pode resolver e nada mais pode avançar.

Para interromper, aperte Esc ou escreva "para". Vale só para a sessão que iniciou; outras sessões no mesmo projeto não são afetadas. Não libera nenhuma permissão: push, deploy e ações externas continuam exigindo pedido seu.

## Painel ao vivo

```bash
~/.claude/claude-stack/bin/painel      # depois abra http://127.0.0.1:7788
```

- **Esquerda:** sessões do Claude Code, com projeto, estado (trabalhando, aguardando você, ociosa), número de ações e skill ativa.
- **Agentes:** uma raia para a sessão principal e outra para cada subagente lançado, mostrando o que cada um está fazendo agora.
- **Linha do tempo:** cada comando, arquivo lido ou editado, busca e erro, com horário e o agente que fez.
- **Filtros:** por projeto, busca por texto, só sessões ativas, e uma visão com todas as sessões juntas.

Os eventos ficam em `.estado/eventos.jsonl` (permissão 0600). Tokens, senhas e chaves são mascarados antes de gravar e o arquivo é rotacionado em 20 MB. Para parar de registrar, rode `./install.sh --desinstalar` ou remova os hooks `registrador.py`.

## Caçador de bugs de tempos em tempos

Cada `/cacar-bugs` é uma passada. Ela só observa: roda typecheck, lint e testes, revisa os commits desde a passada
anterior, investiga uma área do código por vez (em rodízio) e sobe o app em localhost. O que confirma vai para
`docs/claude-stack/bugs/backlog.md`, sem duplicar. O que não se reproduz mais é marcado como resolvido. Não edita
código e não faz commit, então pode rodar ao lado de outras sessões. Os testes de integração são pulados quando outra
suíte está rodando, porque as duas dividiriam o banco de teste.

Duas formas de repetir:

```bash
# com uma sessão aberta: a cada 2 horas, enquanto a sessão estiver aberta
/loop 2h /cacar-bugs

# sem sessão (cron): dias úteis, das 9h às 21h, de 3 em 3 horas
./install.sh --cacar-bugs ~/projetos/meu-app
./install.sh --cacar-bugs ~/projetos/meu-app "0 */2 * * *"   # outro horário
./install.sh --sem-cacar-bugs ~/projetos/meu-app              # parar
```

O cron chama `bin/cacar-bugs`, que roda `claude -p /cacar-bugs` com `--permission-mode dontAsk`: o que não está na
lista do script é negado, sem pergunta. Na lista entram leitura, escrita só em `docs/claude-stack/bugs/`, git de
leitura, `npm test`/`npm run`, `curl` em localhost e `pgrep`/`kill`. Ficam negados commit, push, stash, checkout,
reset, instalação, migração e internet. O `guarda` continua valendo. Há um lock por projeto (uma passada por vez) e um
teto de 45 min (`CACAR_BUGS_MINUTOS`). O log fica em `.estado/cacar-bugs-<projeto>.log`. Cada passada gasta uso do seu
plano do Claude: ajuste o horário para o quanto quer gastar.

## Acompanhar o gstack

`/verificar-gstack` (ou `bin/verificar-gstack`) faz `git fetch` do gstack para `upstream/gstack` e gera um relatório em `relatorios/` com:
- skills novas e alteradas;
- arquivos sensíveis que mudaram (instalador, hooks, CI, telemetria);
- linhas adicionadas com sinais de alerta (rede, eval, sudo, telemetria);
- a lista de commits.

O código do gstack nunca é executado. Um lembrete aparece no início das sessões quando a última verificação tiver mais de 7 dias (`CLAUDE_STACK_LEMBRETE_DIAS` muda o intervalo).

## Testes

```bash
python3 -I tests/test_guarda.py
python3 -I tests/test_verificar_skill.py
```

Veja [SEGURANCA.md](SEGURANCA.md) para o modelo de segurança e o que o claude-stack **não** protege.
