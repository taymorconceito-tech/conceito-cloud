# 0004. Banco PostgreSQL + TypeORM, tudo em docker-compose

Status: aceita | Data: 2026-12-11

## Contexto

O servidor (NestJS, ADR 0001) precisa de um banco para usuários, sessões, senhas de app, metadados de arquivos, versões, lixeira e links públicos (ADRs 0002 e 0003). Vários clientes gravam ao mesmo tempo: web, WebDAV e os programas de sincronização dos dois sócios. A equipe conhece o fluxo do scalex: PostgreSQL + TypeORM com migrações pelo CLI, tudo em docker-compose. O mesmo pacote precisa rodar no PC de desenvolvimento e no mini PC.

## Opções consideradas

1. **PostgreSQL + TypeORM** (igual ao scalex).
   - Prós: familiar; aguenta bem escritas simultâneas.
   - Contras: um serviço a mais.
2. **SQLite + TypeORM.**
   - Prós: um arquivo, sem serviço.
   - Contras: um escritor por vez; migração futura.

## Decisão

**PostgreSQL + TypeORM, e a aplicação inteira em docker-compose** (decisão do usuário).

**Banco:**
- PostgreSQL na versão estável atual, com imagem oficial `postgres:<major>-alpine` e versão fixada no plano.
- TypeORM com `@nestjs/typeorm`, entidades por módulo e **migrações versionadas** (`migration:generate` e `migration:run`, como no scalex). `synchronize` sempre desligado.

**`docker-compose.yml` com os serviços:**

| Serviço | O que roda | Exposição |
|---|---|---|
| `db` | PostgreSQL, volume `pgdata` | só na rede interna do compose |
| `api` | NestJS (API, WebDAV, tus, sessões); roda as migrações ao subir | só na rede interna |
| `web` | nginx: serve o React compilado (PWA) e faz proxy de `/api`, `/dav` e `/uploads` para `api`; segundo `server` na porta 8443 só para `/s/<token>` (links temporários) | para a tailnet via `tailscale`; no host só `127.0.0.1:8080` para manutenção |
| `tailscale` | `tailscaled` + Tailscale Serve (HTTPS na tailnet) | rede privada Tailscale (ADR 0009) |
| `funil` | liga e desliga o Funnel da porta 8443 conforme haja link ativo | interno |
| `backup` | restic agendado: `pg_dump` + `DATA_DIR` + `.env` para disco USB | interno |

*Atualizado em 2026-12-11 pelo ADR 0009: entraram `tailscale`, `funil` e `backup`.*

**Volumes:**
- `pgdata`: dados do PostgreSQL.
- `DATA_DIR`: arquivos, `.versoes`, `.lixeira` e `.tmp` (ADR 0002), montado como pasta do host para ficar acessível sem o Docker, num disco escolhido no `.env`.

**nginx:**
- configurado para arquivos grandes e WebDAV: `client_max_body_size 0`, `proxy_request_buffering off` e `proxy_buffering off` nas rotas de dados, e repasse dos métodos WebDAV;
- cabeçalhos de segurança no nginx.

**Ambientes e operação:**
- `docker-compose.override.yml` para desenvolvimento: código montado com recarga automática e portas de depuração.
- O acesso de fora (Tailscale) e o backup estão no ADR 0009.
- Healthchecks em todos os serviços e `restart: unless-stopped`, para o mini PC voltar sozinho depois de uma queda de energia.

## Consequências

Mais fácil:
- Um comando (`docker compose up -d`) sobe tudo igual no PC e no mini PC.
- O fluxo de banco e migrações é o mesmo do scalex.
- O Node e o PostgreSQL não precisam ser instalados no mini PC, só o Docker.

Mais difícil:
- **O Docker precisa estar instalado.** Nesta máquina de desenvolvimento (Windows 11) ainda não há Docker nem WSL. É preciso instalar o Docker Desktop, que usa o WSL 2.
- **Desempenho em desenvolvimento no Windows:** pastas do Windows montadas no contêiner são lentas. O código deve ficar dentro do WSL ou usar volumes nomeados.
- **Backup:** além da pasta de arquivos, precisa de `pg_dump`. Entra no script de backup.
- **O programa de sincronização (Go) não vai no compose:** ele roda no Windows de cada sócio.
