# Plano de implementação: Conceito Cloud

Data: 2026-12-11 | Base: [design doc](ideia-2026-12-11-conceito-cloud.md), [arquitetura](arquitetura.md), ADRs 0001–0009

## 1. Estrutura do repositório

```
conceito-cloud/
  apps/
    api/            NestJS 12 (TypeScript)
    web/            React 19 + Vite 8 (TypeScript), PWA
  packages/
    shared/         tipos e DTOs comuns entre api e web
  sync/             programa de sincronização (Go)
  deploy/
    nginx/          conf do web (:80 e :8443)
    funil/          sidecar que liga/desliga o Funnel
    backup/         scripts do restic
  scripts/          gerar-segredos, testar-restauracao, criar-usuario
  docs/             guias de uso + docs/claude-stack
  docker-compose.yml  docker-compose.override.yml  docker-compose.test.yml
  .env.example
```

npm workspaces na raiz (`apps/*`, `packages/*`). O Go é um módulo à parte em `sync/`.

## 2. Modelo de dados (PostgreSQL)

| Tabela | Campos principais |
|---|---|
| `users` | id, email (único), nome, papel (`admin`/`membro`), firebase_uid (nulo até o 1º login), ativo, criado_em |
| `sessions` | id (aleatório, hash no banco), user_id, criado_em, expira_em, ultimo_uso, user_agent, ip |
| `app_passwords` | id, user_id, nome do dispositivo, hash argon2id, criado_em, ultimo_uso, revogada_em |
| `spaces` | id, tipo (`empresa`/`pessoal`), dono_id (nulo para empresa), raiz relativa |
| `nodes` | id (estável), space_id, parent_id, nome, tipo (arquivo/pasta), tamanho, sha256, etag, mtime, criado_por, atualizado_em, excluido_em (nulo) |
| `versions` | id, node_id, n, tamanho, sha256, caminho em `.versoes`, criado_por, criado_em |
| `trash` | id, node_id, caminho original, excluido_por, excluido_em, caminho em `.lixeira` |
| `changes` | seq (bigserial), space_id, node_id, tipo (`create`/`update`/`move`/`delete`/`restore`), caminho, etag, quando |
| `share_links` | id, token_hash, node_id, criado_por, expira_em, senha_hash (nula), revogado_em, downloads |
| `share_access_log` | id, link_id, quando, ip, user_agent |
| `login_attempts` | chave (ip/usuário), falhas, bloqueado_ate |

Índices: `nodes(space_id, parent_id, nome)` único entre não excluídos; `changes(seq)`; `share_links(token_hash)`.

## 3. Estados e fluxos (resumo; detalhes nos ADRs)

- **Arquivo:** inexistente → enviando (`.tmp`) → ativo ⇄ (sobrescrito → nova versão) → na lixeira → restaurado ou expurgado.
- **Link:** ativo → expirado | revogado. O `funil` liga com ≥1 link ativo e desliga com 0.
- **Sessão:** criada → renovada a cada uso → expirada | encerrada (logout ou revogação).
- **Sincronização (por item):** ver a tabela do ADR 0006.

## 4. Casos de borda

| Caso | Tratamento |
|---|---|
| Dois envios do mesmo arquivo ao mesmo tempo | O último a concluir vence; o anterior vira versão. Nada é perdido |
| Renomear para um nome que já existe | 409, com sugestão "Nome (2)" |
| Nome inválido no Windows (`CON`, `a:b`, final com ponto ou espaço) | Recusado com mensagem clara (o programa de sincronização precisa recriá-lo) |
| Caminho com `..`, barra invertida ou link simbólico | Recusado antes de tocar o disco |
| Disco cheio durante o envio | tus falha, o `.tmp` é limpo, o arquivo original fica intacto, aviso na web |
| Queda de energia no meio de uma gravação | Gravação atômica: ou o arquivo antigo, ou o novo. Reconciliação na subida limpa `.tmp` órfãos |
| Arquivo mexido direto no disco do mini PC | Reconciliação detecta, atualiza `nodes` e gera `changes` |
| Pasta com milhares de itens | Listagem paginada por cursor; PROPFIND Depth 1 em streaming |
| Arquivo de 0 byte, arquivo de 50 GB | Ambos suportados (tus; WebDAV sem limite no servidor) |
| Nome com acento, emoji ou maiúscula/minúscula | Unicode normalizado em NFC; conflito de maiúsculas tratado como mesmo nome (o Windows não diferencia) |
| E-mail autorizado entra com outra conta Google | Recusado (comparação pelo e-mail verificado do token) |
| Firebase fora do ar | Acesso de emergência e senhas de app continuam funcionando |
| Link expira durante o download | O download em andamento termina; novos pedidos recebem 410 |
| Excluir pasta com link ativo | O link deixa de funcionar (404) e é revogado |
| Lixeira e versões enchendo o disco | Limpeza agendada (30 dias e 10 versões, configuráveis); aviso com 85% de disco |

## 5. Segurança (o que a auditoria vai conferir)

- Guard global: toda rota exige sessão ou senha de app, exceto `@Public()` (`/s/*`, `/health`, `POST /auth/session`).
- Cookies `httpOnly`, `Secure`, `SameSite=Lax`; anti-CSRF por cabeçalho em métodos que mudam dados.
- Limite de tentativas: login de emergência, senhas de app e senhas de link (5 falhas → bloqueio de 15 min).
- Tokens de link com 128 bits aleatórios, guardados como hash; senhas com argon2id.
- Validação de caminhos (ponto 4 dos casos de borda) num único serviço, coberto por testes.
- Download com `Content-Disposition: attachment` para tipos perigosos (HTML, SVG) e `X-Content-Type-Options: nosniff`; pré-visualização só de tipos seguros.
- Cabeçalhos no nginx: CSP restritiva, `Referrer-Policy`, `frame-ancestors 'none'`.
- A porta 8443 do nginx só responde `/s/*` (teste automatizado garante 404 no resto).
- O `funil` é o único com o socket do Tailscale; código curto e revisado.
- Sem segredos no Git; `.env` validado; logs sem tokens nem senhas.

## 6. Matriz de testes

| Área | Unit | Integração | Ponta a ponta | Manual |
|---|---|---|---|---|
| Validação de caminhos e nomes | ✔ | | | |
| Login Firebase (verificador falso), lista de autorizados | ✔ | ✔ | ✔ | Firebase real |
| Sessões, CSRF, logout | | ✔ | ✔ | |
| Emergência e senhas de app, limite de tentativas | ✔ | ✔ | ✔ | |
| Árvore: listar, criar, renomear, mover, excluir | ✔ | ✔ | ✔ | |
| Gravação atômica, versões, lixeira, reconciliação | ✔ | ✔ | | |
| tus: envio, retomada, 0 byte, arquivo grande | | ✔ | ✔ | Celular |
| Download com Range/ETag | | | ✔ | Vídeo no celular |
| WebDAV (cada método) | | ✔ | ✔ | Windows e rclone |
| Links: expirar, revogar, senha, porta 8443 só `/s` | ✔ | ✔ | ✔ | Funnel real |
| funil liga/desliga | ✔ | | | Tailscale real |
| Web: login, navegar, enviar, mover, lixeira, versões, links | ✔ (Vitest) | | | Navegador e PWA |
| Sincronização: tabela de decisões | ✔ (go test) | | | |
| Sincronização: bateria de cenários com 2 clientes | | ✔ (go test) | | 2 PCs Windows |
| Backup e restauração | | ✔ (script) | | Mensal |

## 7. Passos de implementação

Cada passo: teste primeiro, implementação mínima, suíte inteira verde, commit local. Os marcos M1–M4 entregam a v1 utilizável; M5–M7 a v2; M8 a operação.

### M0. Base do projeto
1. **Esqueleto do monorepo**: workspaces, TypeScript estrito, ESLint/Prettier, `.gitignore`, `.env.example`. *Pronto quando* `npm test` roda (vazio) em api e web.
2. **docker-compose de desenvolvimento**: `db`, `api` (watch), `web` (Vite). Healthchecks. *Pronto quando* `docker compose up` sobe e `/health` responde 200.
3. **Configuração validada** (zod + `@nestjs/config`) e logs pino. *Teste:* subir sem variável obrigatória falha com mensagem clara.
4. **TypeORM + primeira migração** (tabelas da seção 2). *Teste:* migração sobe e desce num banco limpo.

### M1. Acesso
5. **Serviço de usuários** + `scripts/criar-usuario` (cadastra e-mail autorizado). *Teste:* não cria duplicado; e-mail normalizado.
6. **Guard global + `@Public()`** no padrão do scalex. *Teste:* rota sem credencial → 401; `@Public` → 200.
7. **Troca do token Firebase por sessão** (`POST /auth/session`, verificador injetável). *Testes:* token válido de e-mail autorizado → cookie; não autorizado → 403; `email_verified=false` → 403; token inválido → 401; vincula o `firebase_uid` no 1º login.
8. **Sessão por cookie, renovação, logout, CSRF.** *Testes:* expiração, revogação, POST sem cabeçalho CSRF → 403.
9. **Acesso de emergência** (argon2id, limite de tentativas, desligável). *Testes:* 5 erros → bloqueio; desligado → 404.
10. **Senhas de app** (criar, listar, revogar; Basic Auth). *Testes:* revogada → 401; hash nunca devolvido.

### M2. Arquivos no servidor
11. **Serviço de caminhos** (normalização NFC, nomes do Windows, `..`, links simbólicos). *Testes:* tabela de casos válidos e inválidos.
12. **Espaços** (empresa e pessoal) e permissões. *Teste:* membro não vê o pessoal do outro.
13. **Árvore**: listar (cursor), criar pasta, renomear, mover, copiar. *Testes:* conflitos de nome, mover para dentro de si mesmo → 400.
14. **Gravação atômica + versões** (`.tmp` → `rename`; anterior → `.versoes`). *Testes:* sobrescrever gera versão; falha no meio não corrompe.
15. **Lixeira**: excluir, listar, restaurar (com conflito de nome), expurgo agendado. *Testes:* restaurar para pasta que não existe mais recria o caminho.
16. **Versões**: listar e restaurar; limpeza por número e dias.
17. **Registro de mudanças** (`changes`) em todas as operações + `GET /changes?since=`.
18. **Reconciliação** disco × banco na subida e sob demanda. *Teste:* arquivo criado direto no disco aparece; `.tmp` órfão é limpo.
19. **Envio tus** (`@tus/server`, pedaços de 50 MB, finalização com o passo 14). *Testes:* retomada após interrupção; 0 byte; checksum confere.
20. **Download** com Range, ETag e Content-Disposition seguro. *Testes:* 206 parcial; 304 com If-None-Match.

### M3. Interface web
21. **Base do app**: Vite + React + roteamento, tema Conceito, layout responsivo.
22. **Login** (Firebase popup/redirect, `AuthContext` como no scalex, troca por sessão) e tela de acesso negado.
23. **Navegador de arquivos**: lista, migalhas, seleção, menus (renomear, mover, excluir, baixar), busca por nome.
24. **Envio** com `tus-js-client`: arrastar e soltar, vários arquivos, progresso, pausar e retomar.
25. **Pré-visualização** de PDF, imagem e vídeo (somente tipos seguros).
26. **Lixeira e versões** na web.
27. **Configurações**: senhas de app (criar e copiar uma vez, revogar), sessões ativas.
28. **PWA**: manifest, ícones, instalação, envio de fotos pelo celular.

### M4. WebDAV e links
29. **WebDAV** em `/dav`: OPTIONS, PROPFIND, GET/HEAD, PUT, DELETE, MKCOL, COPY, MOVE, LOCK/UNLOCK, ligado aos serviços de M2. *Testes:* um por método + respostas multistatus válidas.
30. **Links temporários**: criar (24 h, máximo de 7 dias), senha opcional, revogar, página `/s/<token>`, download de arquivo e de pasta (zip em streaming), log de acesso. *Testes:* expirado → 410; revogado → 404; senha errada → limite.
31. **`/internal/links/ativos`** (só na rede interna do compose) + **sidecar `funil`**. *Testes:* liga com 1 link, desliga com 0 (Tailscale simulado).
32. **nginx de produção**: `:80` completo, `:8443` só `/s/*`, cabeçalhos de segurança, configuração para arquivos grandes e WebDAV. *Teste:* `:8443/api` → 404.
33. **Guia de uso**: mapear a unidade WebDAV no Windows (inclusive o limite do registro), rclone, instalar a PWA.

### M5. Programa de sincronização (Go)
34. **Módulo Go, configuração e login** por senha de app (Gerenciador de Credenciais do Windows).
35. **Cliente da API**: changes, listagem, download, envio tus em Go.
36. **Estado local** (SQLite) e **varredura** da pasta.
37. **Motor de decisão** (tabela do ADR 0006) como função pura. *Teste:* cada linha da tabela.
38. **Executor**: envio, download com troca atômica, movimentos, lixeira do Windows, cópias de conflito.
39. **Observação** com fsnotify + debounce + varredura periódica; modo sem conexão.
40. **Proteções**: exclusão em massa, arquivos ignorados, nomes inválidos.
41. **Bandeja** (systray): status, pausar, abrir pasta, abrir web.
42. **Bateria de cenários**: 2 clientes simulados + servidor de teste (conflito, renomear durante a sincronização, exclusão em massa, 5.000 arquivos, queda de rede). *Pronto quando* tudo passar sem perda.
43. **Empacotar** `conceito-sync.exe` e escrever o guia de instalação.

### M6. Implantação
44. **Serviço `tailscale`** no compose (Serve na tailnet, estado em volume) + guia de criação da conta e dos aparelhos.
45. **Serviço `backup`** (restic: pg_dump + DATA_DIR + .env, agenda, retenção, check) + `scripts/testar-restauracao`. *Teste:* restaurar do zero e comparar hashes.
46. **`scripts/gerar-segredos`** e **guia de instalação no mini PC** (Linux, Docker, disco de dados, disco USB, nobreak).

### M7. Qualidade e entrega (etapas 5 a 8 do /criar)
47. QA em localhost, auditoria de segurança, revisão, README final e commit.

## 8. Dependências (versões a travar no `package-lock.json` e `go.sum` na instalação)

**Ambiente (instalado por você nesta máquina):**
- Docker Desktop (com WSL 2): necessário para banco, testes de integração e compose.
- Node.js **26 LTS**.
- Go **1.27.x**.

**Imagens Docker:**
- `postgres:18-alpine`
- `node:26-alpine` (build e runtime da api)
- `nginx:stable-alpine`
- `tailscale/tailscale:stable`
- `restic/restic:0.19.1`

**api (npm):**
- `@nestjs/core`, `@nestjs/common`, `@nestjs/platform-express`, `@nestjs/config`, `@nestjs/typeorm`, `@nestjs/swagger` (12.x)
- `typeorm` 1.1.x, `pg` 8.x
- `firebase-admin` 14.x
- `@tus/server` 2.x, `@tus/file-store` 2.x
- `argon2`
- `zod`
- `nestjs-pino` + `pino`
- `cookie-parser`
- `archiver` (zip em streaming dos links de pasta)
- Dev: `jest` 30, `ts-jest`, `supertest`, `@nestjs/testing`, `typescript`, `eslint`, `prettier`

**web (npm):**
- `react` / `react-dom` 19.3.x, `react-router` 7.x
- `firebase` 12.x
- `tus-js-client` 4.x
- `@tanstack/react-query` (cache das listagens)
- `pdfjs-dist` (pré-visualização de PDF)
- Dev: `vite` 8.x, `@vitejs/plugin-react`, `vite-plugin-pwa` 1.x, `vitest`, `@testing-library/react`, `@testing-library/user-event`, `jsdom`, `tailwindcss` 4.x (como no scalex)

**sync (Go):**
- `github.com/fsnotify/fsnotify` v1.10.x
- `modernc.org/sqlite`
- `fyne.io/systray`
- `github.com/danieljoos/wincred` (Gerenciador de Credenciais)
- Cliente tus: implementação própria e pequena sobre `net/http`, para evitar dependência sem manutenção.

Antes de instalar, cada versão é conferida no registro (`npm view`, `go list -m -versions`) e em avisos de segurança. Uma troca de versão principal vira nota em `progresso.md`.

## 9. Pendências que dependem de você

| Quando | O quê |
|---|---|
| Antes da Fase 2 | Instalar Docker Desktop (com WSL 2; reinicia o PC), Node.js 26 LTS e Go 1.27. Reabrir o Claude Code na pasta do projeto |
| Antes do M1 real (os testes usam login simulado) | Criar o projeto no Firebase, ativar o provedor Google e registrar um app web (roteiro no guia) |
| M6 | Criar a conta Tailscale (plano Personal) e gerar uma auth key |
| Implantação | Mini PC com Linux, disco de dados e disco USB para o backup |

## 10. Riscos do plano

- **WebDAV próprio** (passo 29) é o ponto técnico mais incerto. Se o Windows recusar algo, os testes manuais do passo 33 vão mostrar, e corrigimos antes de seguir.
- **Programa de sincronização** (M5) é o mais arriscado para os dados. Ele só é usado com arquivos reais depois da bateria do passo 42.
- **Tamanho:** 47 passos. A construção leva várias sessões. O progresso fica no kanban e em `progresso.md`, e cada marco é usável sozinho.
