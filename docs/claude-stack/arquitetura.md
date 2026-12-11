# Arquitetura: Conceito Cloud

Data: 2026-12-11 | Decisões: [ADRs](adr/)

## Visão geral

```
 APARELHOS DE VOCÊS (com app Tailscale)                  PESSOA DE FORA (sem Tailscale)
 ┌──────────────┐ ┌──────────────┐ ┌──────────────────┐   ┌───────────────────────┐
 │ Navegador /  │ │ Unidade de   │ │ Programa de      │   │ Navegador             │
 │ PWA celular  │ │ rede WebDAV  │ │ sincronização    │   │ abre /s/<token>       │
 │ (React)      │ │ ou rclone    │ │ (Go, Windows)    │   │ (só enquanto o link   │
 │  │ Firebase  │ │              │ │ SQLite local     │   │  estiver ativo)       │
 │  │ login     │ │              │ │ fsnotify         │   └──────────┬────────────┘
 └──┼───────────┘ └──────┬───────┘ └────────┬─────────┘              │
    │ HTTPS               │ HTTPS            │ HTTPS                  │ HTTPS :8443
    │ (cookie de sessão)  │ (senha de app)   │ (senha de app)         │ Tailscale Funnel
 ═══╪═════════════════════╪══════════════════╪═══════  REDE PRIVADA ══╪═══ (liga/desliga
    │   Tailscale Serve   │  :443 só tailnet │                        │     sob demanda)
 ┌──▼─────────────────────▼──────────────────▼────────────────────────▼──────────────┐
 │ MINI PC (Linux + Docker)                         docker-compose                    │
 │                                                                                     │
 │  ┌────────────┐      ┌──────────────────────────────────────────┐                  │
 │  │ tailscale  │─────▶│ web (nginx)                              │                  │
 │  └─────▲──────┘      │  :80   SPA React + /api /dav /uploads ───┼──┐               │
 │        │ socket      │  :8443 SÓ /s/<token> (links temporários)─┼──┤               │
 │  ┌─────┴──────┐      └──────────────────────────────────────────┘  │               │
 │  │ funil      │── GET /internal/links/ativos ──────────────┐       │               │
 │  └────────────┘                                            ▼       ▼               │
 │                      ┌──────────────────────────────────────────────────┐          │
 │                      │ api (NestJS 12)                                  │          │
 │                      │  Auth: guard global, Firebase verifyIdToken,     │          │
 │                      │        sessões, senhas de app, emergência        │          │
 │                      │  Arquivos: árvore, gravação atômica, versões,    │          │
 │                      │        lixeira, reconciliação, registro changes  │          │
 │                      │  tus (/uploads) · WebDAV (/dav) · links (/s)     │          │
 │                      └───────────┬──────────────────────┬───────────────┘          │
 │                                  │ TypeORM              │ fs                       │
 │                      ┌───────────▼───────┐   ┌──────────▼──────────────────────┐   │
 │                      │ db (PostgreSQL 18)│   │ DATA_DIR (pasta do host)        │   │
 │                      │ volume pgdata     │   │ arquivos/ .versoes/ .lixeira/   │   │
 │                      └───────────▲───────┘   │ .tmp/                           │   │
 │                                  │ pg_dump   └──────────▲──────────────────────┘   │
 │                      ┌───────────┴──────────────────────┴──┐                       │
 │                      │ backup (restic, 03:00)              │──▶ disco USB externo  │
 │                      └─────────────────────────────────────┘                       │
 └─────────────────────────────────────────────────────────────────────────────────────┘
                                          ▲
                      Google / Firebase Auth (só o navegador fala com ele; a api valida
                      o ID token com as chaves públicas do Google)
```

## Fronteiras de confiança

1. **Internet → mini PC.** Fechada, sem porta aberta no roteador. Só existe a porta 8443 via Funnel, e **só enquanto houver link ativo**. Ela atende apenas `/s/<token>`.
2. **Tailnet → mini PC.** Apenas aparelhos logados na conta Tailscale de vocês. Mesmo dentro da tailnet, toda rota exige sessão (cookie) ou senha de app, exceto `/s/` e o health check.
3. **Navegador → Firebase.** O login com o Google acontece no Firebase. A api só confia no ID token depois de `verifyIdToken` e da lista de e-mails autorizados.
4. **api → disco.** Todo caminho vindo do cliente é normalizado e validado contra a raiz do espaço (sem `..`, sem links simbólicos para fora) antes de tocar o disco.
5. **funil → tailscaled.** Único serviço com o socket do Tailscale. Não acessa banco nem arquivos; só lê um booleano da api.

## Fluxos principais

- **Login web:** popup do Google pelo Firebase → ID token → `POST /api/v1/auth/session` → verificação, lista de autorizados, sessão no banco → cookie `httpOnly`.
- **Envio pela web:** tus em pedaços de 50 MB para `.tmp/` → ao concluir: versão anterior para `.versoes/`, `rename` atômico, linha em `changes`.
- **Sincronização:** o programa lê `changes?since=` a cada 30 s e observa a pasta local → decide por item pela tabela de três pontas (ADR 0006) → envia por tus ou baixa com troca atômica.
- **Link temporário:** usuário cria o link (24 h) → o `funil` percebe o link ativo e liga o Funnel :8443 → a pessoa de fora baixa → o link expira → o `funil` desliga o Funnel.
- **Backup diário:** `pg_dump` + `DATA_DIR` + `.env` → restic cifrado no disco USB; restauração testada todo mês.

## ADRs

| # | Decisão |
|---|---|
| [0001](adr/0001-stack.md) | NestJS 12 + React no produto; Go no programa de sincronização |
| [0002](adr/0002-armazenamento.md) | Arquivos com os nomes reais no disco; versões, lixeira e .tmp separados |
| [0003](adr/0003-login.md) | Firebase Auth com Google no modelo do scalex, com lista de autorizados e sessão por cookie |
| [0004](adr/0004-banco-e-docker-compose.md) | PostgreSQL + TypeORM; tudo em docker-compose |
| [0005](adr/0005-api-webdav-upload.md) | API REST, WebDAV próprio, envio com tus, links temporários |
| [0006](adr/0006-sincronizacao.md) | Sincronização por registro de mudanças, três pontas e conflitos sem perda |
| [0007](adr/0007-configuracao-segredos.md) | Configuração por .env validado na subida |
| [0008](adr/0008-testes.md) | Estratégia de testes |
| [0009](adr/0009-acesso-remoto-e-backup.md) | Tailscale, Funnel sob demanda para links, backup com restic |
