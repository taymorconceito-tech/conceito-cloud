# Progresso — conceito-cloud (/criar)

**Objetivo:** nuvem própria de arquivos (substitui o Google Drive). Nextcloud e OpenCloud (opencloud-eu/opencloud) servem só de referência; a aplicação é nossa.
**Usuários:** você + sócio. Uso classificado pelo usuário como pessoal.
**Requisito:** acesso de qualquer lugar, 100% privado (Tailscale); links temporários de 1 dia sob demanda.
**Path:** C:\Users\taymo\projects\conceito-cloud (remoto: github.com/taymorconceito-tech/conceito-cloud, via SSH)

**Kanban:** https://claude.ai/artifact/6kMSXbum9GPA2XpWKj7Qwh (artifact 2e8b45a7-96cd-44bb-b6c3-af83504e6030, coleção `cards`, documentos `p01` a `p47`, campo `status`: backlog/todo/doing/review/done). Atualizar os cartões a cada etapa. Substitui o quadro antigo (905d9696-1c85-47ec-afdf-94ade13ad65b), inacessível nesta conta.

## Etapa atual
Plano concluído: os 47 passos estão feitos. **Falta o que depende de pessoas**: a lista está em "A conferir por uma pessoa", e o caminho é o [guia de instalação](../guia-de-instalacao.md).

### Ao retomar
- Abrir o projeto em **uma janela só**: em 2026-12-11 duas sessões do Claude fizeram o passo 31 ao mesmo tempo e uma sobrescreveu a outra.
- **De outro PC:** conferir com `git status -sb` se há commits locais sem `git push`; se houver, reabrir este mesmo Codespace ou pedir ao usuário o `push` antes.
- `cd /workspaces/conceito-cloud`; se faltar `node_modules`, `npm ci`; depois `npm test` (141 testes da api, 17 da web, mais os de `deploy/` com Docker e os do Go; leva de 5 a 10 minutos). Só os do Go: `npm run test:sync`. Só os de `deploy/`: `npm run test:deploy`.
- Não há passo pendente no plano. Mover os cartões do kanban a cada passo.
- Regras de sempre seguem valendo: commits locais, pequenos, imperativo, **sem assinatura de IA**; **não dar `git push`** sem o usuário pedir; não instalar pacote fora do plano sem perguntar; segredos nunca no Git.

## Etapas
- [x] 0. Setup
- [x] 1. Design doc (aprovado 2026-12-11; atualizado com Tailscale e links temporários)
- [x] 2. Decisões de arquitetura (ADRs 0001–0009 + arquitetura.md; 0005–0009 aceitos via "segue com as recomendações")
- [x] 3. Plano (docs/claude-stack/plano-2026-12-11-conceito-cloud.md, aprovado pela mensagem de CONTINUAR.md)
- [x] 4. Implementação
- [x] 5. QA
- [x] 6. Segurança
- [x] 7. Revisão
- [x] 8. Entrega (falta a instalação real)

## Passos do plano
- [x] 1. Esqueleto do monorepo
- [x] 2. docker-compose de desenvolvimento (`docker compose up` + `/health` 200 conferidos)
- [x] 3. Configuração validada e logs
- [x] 4. TypeORM e primeira migração
- [x] 5. Serviço de usuários e scripts/criar-usuario.sh
- [x] 6. Guard global e @Public()
- [x] 7. Troca do token Firebase por sessão (Google simulado nos testes)
- [x] 8. Sessão por cookie, renovação, logout, CSRF
- [x] 9. Acesso de emergência
- [x] 10. Senhas de app
- [x] 11. Serviço de caminhos e nomes
- [x] 12. Espaços e permissões
- [x] 13. Árvore: listar, criar, renomear, mover, copiar, buscar
- [x] 14. Gravação atômica e versões
- [x] 15. Lixeira e expurgo agendado
- [x] 16. Versões: listar, restaurar, limpar
- [x] 17. Registro de mudanças
- [x] 18. Reconciliação disco × banco
- [x] 19. Envio tus com retomada
- [x] 20. Download com Range e ETag
- [x] 21. Base do app web e tema
- [x] 22. Login e tela de acesso negado
- [x] 23. Navegador de arquivos e busca
- [x] 24. Envio com arrastar, progresso, pausa e retomada (inclui pastas)
- [x] 25. Pré-visualização de PDF, imagem, vídeo, áudio e texto
- [x] 26. Lixeira e versões na web
- [x] 27. Configurações: senhas de app e sessões
- [x] 28. PWA
- [x] 29. WebDAV em /dav (OPTIONS/PROPFIND/PROPPATCH/GET/HEAD/PUT/DELETE/MKCOL/COPY/MOVE/LOCK/UNLOCK)
- [x] 30. Links temporários /s/<token> (24 h, máx. 7 dias, senha opcional, revogar, pasta em zip)
- [x] 31. Sidecar `funil` (deploy/funil): liga o Funnel com link ativo, desliga sem nenhum
- [x] 32. nginx de produção (deploy/nginx): `:80` completo, `:8443` só `/s/<token>`
- [x] 33. Guia de uso (docs/guia-de-uso.md)
- [x] 34. Módulo Go em `sync/`: `conceito-sync entrar`, `status` e `sair`; senha no Gerenciador de Credenciais
- [x] 35. Cliente da API em Go (`sync/internal/nuvem`): mudanças, listagem, download e envio com retomada
- [x] 36. Estado local (`sync/internal/estado`) e varredura da pasta (`sync/internal/varredura`)
- [x] 37. Motor de decisão (`sync/internal/decisao`)
- [x] 38. Executor (`sync/internal/execucao`) e cópia da árvore da nuvem (`sync/internal/espelho`)
- [x] 39. Motor (`sync/internal/motor`): observação da pasta, ciclo periódico e modo sem conexão
- [x] 40. Proteção contra exclusão em massa
- [x] 41. Bandeja do Windows (`sync/internal/bandeja`)
- [x] 42. Bateria de cenários com dois computadores (`sync/internal/motor`)
- [x] 43. Programa para Windows (`scripts/gerar-sync.sh`) e guia (docs/guia-de-sincronizacao.md)
- [x] 44. Serviço `tailscale` no compose (Serve em deploy/tailscale/serve.json); conta e aparelhos no guia de instalação
- [x] 45. Serviço `backup` (deploy/backup), `scripts/testar-restauracao.sh` e `scripts/restaurar-backup.sh`
- [x] 46. `BACKUP_SENHA` no gerar-segredos e guia de instalação (docs/guia-de-instalacao.md)
- [x] 47. QA com as imagens de produção, auditoria de segurança, revisão de perda de dados e README final
- [x] 48. (extra) Instalador para Windows; instala, abre e remove no Windows do GitHub
- [x] 49. (extra) Entrar com o Google no programa do Windows, com escolha da conta; falta uma pessoa testar

- [x] 50. (extra) Acesso só por SSH, sem o Tailscale (ADR 0011); falta testar com o servidor de vocês
- [x] 51. (extra) Instalador do servidor Linux num comando só, para o acesso por SSH; testado num Ubuntu 24.04 limpo (contêiner), falta o computador da empresa

## Versões conferidas na instalação (2026-12-11)
- Mudaram de versão principal desde o plano, usamos a atual: react-router 8, firebase (web) 13, vite-plugin-pwa 2.
- TypeScript fica em 6.0.x: ts-jest, typescript-eslint e @nestjs/swagger ainda não aceitam o 7.
- Pacotes de apoio fora do plano, liberados pelo usuário: rxjs, reflect-metadata, pino-http, workbox-build, workbox-window, @testing-library/dom, @types/*, typescript-eslint, @tailwindcss/vite.
- `npm audit`: 0 em produção; 18 moderados só em desenvolvimento (glob, via Jest 30.5). Rever quando o Jest atualizar.

## Decisões tomadas na Fase 2
- O Firebase é usado somente para autenticação (confirmado pelo usuário).
- Em desenvolvimento os contêineres usam `node:26-slim` com o `node_modules` do Codespace (os binários nativos não servem no alpine). A produção usa alpine.

- Ajustes do login no ADR 0010 (sem checagem de revogação do Firebase, login de no máximo 10 min, sem @nestjs/config).
- A validação usa zod, sem classes DTO; o Swagger fica de fora até fazer falta.

- Uma escrita por vez na nuvem (trava no PostgreSQL). O conteúdo chega a `.tmp` fora da trava, então só o rename espera. Garante disco e banco iguais e `changes` em ordem.
- Mudança em pasta gera uma linha só em `changes`, que vale para tudo dentro dela. Mover entre espaços vira `delete` num e `create` no outro.
- A exclusão e o envio aceitam a ETag esperada (412 se mudou): protege a sincronização de passar por cima de edição não vista.
- Reconciliação: se sumirem itens demais do disco (mais de 10 a 50, conforme o total), para e avisa em vez de propagar a exclusão. O servidor não sobe se DATA_DIR não tiver o arquivo `.conceito-cloud` (disco desmontado).
- Alteração feita direto no disco não gera versão do conteúdo anterior (ele já não existe mais).

- Teste real em 2026-12-11: envio de 2 GB pelo servidor da web, interrompido e retomado em 1,2 GB, com hash igual no servidor e no download (44 s).

- WebDAV (classes 1 e 2) escrito à mão em `/dav` como middleware antes do roteador do Nest; só senhas de app (Basic), não o cookie da web. PROPPATCH guarda a data do Windows (`definirData`, sem versão). Arquivo criado vazio e depois preenchido não deixa versão vazia (macOS/Office). DELETE/MOVE mandam o substituído para a lixeira.
- Links temporários `/s/<token>`: token só no URL, nunca no banco (guardamos o hash). 24 h por padrão, máximo `LINK_MAX_DIAS` (7). Senha opcional via HMAC + cookie por link. Pasta baixa como zip em streaming (`archiver`). Expirado → 410; revogado/excluído/dono inativo → 404; senha errada → limite (429). Mover item para outro espaço revoga o link.
- `/internal/links/ativos` só responde pela rede interna do compose (trust proxy); o sidecar `funil` liga/desliga o Funnel por ele.
- `funil`: script `sh` na imagem oficial do Tailscale, consulta a cada 60 s (um link novo pode levar até 1 min para abrir de fora). Desliga também se a API falhar 3 vezes seguidas ou se o serviço for parado. Está no perfil `tailscale` do compose até o passo 44 criar o serviço `tailscale`, que deve expor o socket em `/var/run/tailscale/tailscaled.sock` no volume `tailscale-socket`. O CLI 1.104.7 aceita `http://web:8443` como destino.
- Sync, regra central: toda resposta que não é claramente da nossa api (rede caída, 502 do nginx, página de wi-fi, JSON estranho) vira `ErrSemConexao`, nunca "não existe". `Listar` devolve a pasta inteira ou um erro, nunca uma parte.
- Sync: o endereço precisa ser https (menos em localhost) e redirecionamentos não são seguidos, porque a senha vai em toda requisição. Download confere o sha256 com a ETag; envio manda a ETag esperada (vazia = "não deve existir").
- API: o HEAD de um envio tus já concluído devolve também `X-Conceito-Item`, `-Etag` e `-Criado`, para quem perdeu a resposta final.
- Os testes do Go sobem a api de verdade (`sync/internal/servidorteste`), com banco e pasta descartáveis e duas contas; serve de base para o passo 42. `golang.org/x/sys` (já exigido pelo wincred) é usado direto para esconder a senha digitada.
- Sync, ciclo: `espelho.Atualizar` (nuvem) → `varredura.Varrer` (disco) → `decisao.Decidir` → `execucao.Executar`. `PrepararRaiz` só com a base sem itens ali; chamá-la sempre recriaria vazia uma pasta que sumiu, e tudo pareceria excluído.
- Sync, decisão: 900 mil cenários aleatórios por simulador, sem perda. Mover não é editar: se um lado moveu e o outro excluiu, vale a exclusão (com lixeira).
- Sync, executor: confere os dois lados logo antes de cada ação; o que mudou é pulado, e o ciclo seguinte decide de novo. Excluído daqui vai para a lixeira do Windows ou, se ela não aceitar (caminho longo, disco sem lixeira), fica 30 dias em `.conceito-sync-excluidos`.
- Sync, nomes: acento separado da letra (arquivos vindos de Mac) não é sincronizado e gera aviso, porque a nuvem guarda em NFC.
- Sync, motor: ciclo a cada 30 s na nuvem, varredura completa a cada 1 h, 2 s de espera depois de uma mudança no disco. No Windows a observação usa `ReadDirectoryChangesW` direto; o fsnotify fica só para o desenvolvimento no Linux. Se a pasta de um espaço some, qualquer exclusão pede confirmação. Log em `sincronizacao.log` (gira em 5 MB).
- Sync, bateria: `go test ./internal/motor -rodadas N -semente S` repete uma rodada aleatória.
- Backup: a agenda sai depois de uma falha (e 1 h de espera) para o Docker subir o contêiner outra vez; só assim um disco USB conectado depois aparece dentro dele. O repositório só é criado à mão (`iniciar`), para um disco ausente nunca virar backup no disco do servidor.
- Restauração: serviço `restaurar` separado, porque `docker compose run -v …:rw` não anula o `:ro` do serviço. Com `extends` os perfis se somam; daí o `profiles: !override`. `deploy/compose.test.mjs` protege as duas coisas.
- Prova em 2026-12-12 com as imagens de produção: 301 arquivos e o banco, backup, perda total (volumes e pasta), restauração com outra senha do PostgreSQL, tudo igual e a api no ar.
- Tailscale 1.104.7 sobe sem nenhuma capacidade do kernel (modo userspace). Com `TS_SERVE_CONFIG`, a subida zera o Serve/Funnel; o `funil` religa em até 1 min se houver link. `${TS_CERT_DOMAIN}` conferido no código do containerboot.
- Revisão de perda de dados (2026-12-12): depois de restaurar o servidor, os PCs trocavam as edições novas pelas do backup. Agora a tabela `nuvem` guarda uma geração, que a restauração troca; `/changes` a devolve, e o programa, ao ver outra, esquece a base e compara tudo. Restaurar o banco por fora do `restaurar-backup.sh` exige trocar a geração à mão.
- Outras correções da revisão: excluídos no PC não usam mais a Lixeira do Windows; o arquivo é relido antes de ser substituído; versão que sobrou de uma queda não é mais apagada; confirmação do banco sem resposta consulta `pg_xact_status`; estado local em `%LocalAppData%`.
- Auditoria de segurança (2026-12-12): nenhum acesso indevido a arquivos. Corrigidos: limites na porta 8443, lixeira que acompanhava a pasta movida entre espaços, bloqueio de senha por terceiros, HEAD de pasta, XML grande, `<id>.json` do tus, envio sem tamanho declarado, rede do banco separada, log com limite, comando para desativar usuário.
- Riscos aceitos: ao mover do Pessoal para a Empresa as versões vão junto (há aviso na web e no guia); o limite de exclusões vale por ciclo, então exclusões lentas não perguntam (ficam 30 dias guardadas); duas contas do Windows na mesma pasta não são impedidas.
- Links na web (faltava no passo 30, feito junto do 33): "Criar link" no menu do item; "Links ativos" em Configurações, com cancelar.
- O guia recomenda o rclone no Windows: a Microsoft descontinuou o WebClient (WebDAV nativo), que vem parado e tem limite de 50 MB, ajustável até cerca de 4 GB. No rclone use `vendor=owncloud`, que preserva as datas; `nextcloud` recusa o nosso endereço e `other` perde as datas. Testado com o rclone 1.76.1 real: copiar, conferir e montar (no Linux).
- nginx: serviço `web` no compose, no host só em `127.0.0.1:18080`. Na 8443 o caminho é remontado a partir do que a expressão aceitou, e `/internal` dá 404 nas duas portas. O nginx não registra acessos (a api já registra, sem o token dos links).
- CSP da interface: só libera o próprio site, mais Google/Firebase para o login. Recurso externo novo na web exige mudar `deploy/nginx/interface.inc.template`. Trocar os valores `VITE_FIREBASE_*` exige refazer a imagem (`docker compose up -d --build`).
- Prova em 2026-12-11 com as imagens de produção: login de emergência, WebDAV (envio de 60 MB e MOVE), link baixado pela 8443, api recriada com outro IP, e a interface no Chrome sem tela (imagem, PDF, PWA) sem bloqueio da CSP. Para repetir no Codespace: `chromedp/headless-shell` em Docker.
- `LINKS_URL` e `LINK_MAX_DIAS` agora chegam à api pelo compose e estão no `.env.example`.
- `archiver` 8 adicionado ao plano (download de pasta em zip, no servidor e nos links). `overrides` na raiz fixa `minimatch ^11` (vinha de `readdir-glob` do archiver). `npm audit`: 0 em produção.

## A conferir por uma pessoa
- A aparência da interface: conferida no Chrome sem tela (computador, celular, claro e escuro), mas não num aparelho. As cores são uma proposta; trocam-se em `apps/web/src/estilo.css`, e o ícone em `apps/web/public`.
- `conceito-sync entrar` num Windows de verdade: gravação no Gerenciador de Credenciais e senha oculta na digitação (aqui só foi compilado para Windows).
- Programa de sincronização num Windows de verdade: rodar `go test ./...` em `sync/` (sem o servidor, `-short`), arquivo aberto no Office, arquivo somente leitura, caminhos com mais de 260 caracteres, OneDrive, ícone da bandeja e desligamento cancelado. Aqui tudo isso só foi compilado.
- O instalador num Windows de verdade (`ConceitoCloud-Instalador.exe`, extra pedido em 2026-12-12): instalar, errar a senha e reabrir pelo menu Iniciar, reiniciar o Windows, instalar por cima com o programa aberto, desinstalar pelas Configurações. Conferir também se a janela abre no Edge e se **Trocar conta ou pasta** funciona. As telas foram vistas no Chrome sem tela. Aqui só a cópia e a limpeza de arquivos foram testadas; atalho e registro só foram compilados.
- **Pedido em 2026-12-12, por fazer:** arquivos sob demanda (a pasta mostra tudo, e cada arquivo só baixa ao abrir), com a Cloud Files API do Windows. Só pode ser testado num Windows; depende de o usuário autorizar o `push` de um teste no GitHub Actions ou testar no PC dele.
- O guia de uso num Windows de verdade: WinFsp, rclone montado, atalho de inicialização, e a unidade nativa com o ajuste do registro.
- Tailscale real: entrada na rede com a chave, endereço https e Funnel (ligar, abrir um link de fora, desligar). Só com a conta de vocês; a lista está no passo 7 do guia de instalação.
- O guia de instalação num mini PC de verdade, inclusive desconectar e reconectar o disco USB.
- Nos testes o `tailscale` é simulado.
- Login com o Firebase real, inclusive na PWA instalada no celular (o login por redirecionamento pode ser barrado por alguns navegadores).

- `scripts/instalar-servidor.sh` no computador da empresa (decidido em 2026-12-12: o servidor será Linux): a instalação, a porta do roteador e o uso de fora. No contêiner não há systemd nem disco USB de verdade.
- Acesso por SSH com o servidor de vocês: autorizar um computador, login do Google em `localhost`, reiniciar o servidor e ver o programa voltar.

## Kanban: cartões a mover
- Nada pendente em 2026-12-11: o quadro novo já nasceu com os passos 1–30 em `done` e o 31 em `doing`; depois o 31 e o 32 foram para `done`, e depois o 33 para `done` e o 34 para `doing`. Depois 34 e 35 para `done` e o 36 para `doing`. Em 2026-12-12: 36, 37, 38 a 46 em `done`, 47 em `done`.

## Decisões
- Não usar o Nextcloud; construir uma aplicação própria tendo Nextcloud e OpenCloud como referência.
- Motivação: ter um produto próprio (não custo nem espaço).
- Usos a cobrir: navegador, pasta no PC, celular e links temporários.
- Sem edição de documentos no navegador.
- Caminho A: servidor e interface web próprios, celular via PWA, pasta no PC via WebDAV.
- Escopo: v1 + v2 juntas (programa de sincronização próprio para Windows + histórico de versões).
- Hospedagem: local durante o desenvolvimento; depois um mini PC com Linux.
- ADR 0001: NestJS 12 + React (Vite, TS) no servidor e na web; programa de sincronização em Go. Equipe sabe TypeScript. WebDAV escrito por nós.
- ADR 0002: arquivos com os nomes reais no disco; .versoes, .lixeira e .tmp separados; gravação atômica.
- ADR 0003: login via Firebase Auth com Google no modelo do scalex, com lista de autorizados (sem criar usuário), troca do ID token por sessão em cookie, firebase-admin só com o ID do projeto; acesso de emergência e senhas de app.
- ADR 0004: PostgreSQL + TypeORM (migrações como no scalex); tudo em docker-compose.
- ADR 0005: API REST /api/v1, tus (pedaços de 50 MB), WebDAV próprio em /dav, ETag sha256, registro de mudanças, links /s/<token> (24 h, máximo de 7 dias).
- ADR 0006: sincronização por changes?since + fsnotify + SQLite local; tabela de três pontas; cópias de conflito; pausa em exclusão em massa.
- ADR 0007: .env validado na subida (zod); .env.example no Git; segredos fora dos logs.
- ADR 0008: Jest (api), Vitest (web), go test + bateria de cenários (sync), script de restauração.
- ADR 0009: Tailscale Personal (sem Cloudflare, por decisão do usuário); Funnel só na porta 8443 (/s/*) e só enquanto houver link ativo (sidecar funil); backup restic diário para disco USB.

## Premissas
- Ver docs/claude-stack/ideia-2026-12-11-conceito-cloud.md.

## Pendências
- Ambiente local Windows: sem Docker (não roda nesta máquina), sem Node e sem Go. Substituído pelo Codespaces (ver abaixo).
- Python não instalado e symlinks indisponíveis (sem Modo de Desenvolvedor): os scripts bin/ do claude-stack (modo-auto, dev-auto) não rodam. O modo construção terá de ser configurado de outro jeito (settings.local.json do projeto) ou o Python instalado.
- Firebase: projeto e app web a criar pelo usuário (antes do teste real de login).
- Tailscale: conta e auth key a criar pelo usuário (na instalação do mini PC).
- O backup não avisa sozinho quando falha (só `docker compose ps`). Sugestão a decidir: aviso na web para o administrador.
- Versões de react-router, tailwind, @tanstack/react-query, pdfjs-dist, archiver, argon2 e wincred ainda não conferidas: conferir no registro antes de instalar.
- Ambiente de desenvolvimento (2026-12-11): Docker não roda nesta máquina Windows. Desenvolvimento no GitHub Codespaces (.devcontainer com Docker-in-Docker, Node 26, Go 1.27 e Claude Code). Servidor final continua sendo o mini PC. Ao retomar no Codespace: ler este arquivo e continuar da etapa atual. As skills do claude-stack e a memória local do Claude não existem no Codespace.
- Skills de UI/UX (2026-12-14): `ui-ux-pro-max` (commit dc79809) e `frontend-design` (Anthropic) foram só lidas, como referência para a barra e as configurações do app de celular. Nenhuma foi instalada, e o código da primeira não foi executado nem revisado por inteiro: instalar exige concluir a verificação.
- Tailscale dentro do app de celular (2026-12-14, ADR 0013), **em teste**: a parte em Go foi testada do login ao servidor contra um Tailscale de mentira. Falta, num celular de verdade: o APK compilar, entrar no Tailscale pelo navegador, chegar ao servidor pelos dados móveis, trocar de rede no meio, velocidade e bateria. Desligar o vencimento da chave do servidor no painel do Tailscale.
