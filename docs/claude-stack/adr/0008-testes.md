# 0008. Estratégia de testes

Status: aceita | Data: 2026-12-11

## Contexto

Os riscos principais são perda de arquivos, falhas de acesso (login, links temporários, WebDAV) e erros de sincronização. O scalex usa Jest no back-end.

## Decisão

| Camada | Ferramenta | O que cobre |
|---|---|---|
| Back-end, unitário | Jest | Regras de negócio: caminhos e nomes válidos, versões, lixeira, permissões, links, lista de autorizados |
| Back-end, integração | Jest + PostgreSQL de teste (contêiner) + `DATA_DIR` temporário | Repositórios, migrações, gravação atômica, reconciliação disco × banco |
| Back-end, ponta a ponta | Jest + supertest | API, sessões, tus (envio em pedaços e retomada), download com Range, links temporários (expiração, revogação, senha) |
| WebDAV | Jest (protocolo) + roteiro manual | PROPFIND, PUT, MOVE, LOCK etc.; manual com a unidade de rede do Windows e com o rclone |
| Front-end | Vitest + Testing Library | Componentes, fluxo de login (Firebase simulado), envio, navegação |
| Sincronização | `go test` | Regras da tabela do ADR 0006, uma a uma, e **bateria de cenários** com dois clientes simulados contra um servidor de teste: conflito, renomear durante a sincronização, exclusão em massa, milhares de arquivos, queda de rede no meio |
| Funnel sob demanda | Jest + script | Liga com o primeiro link ativo e desliga quando o último expira, sem chamar o Tailscale de verdade nos testes automatizados |
| Backup | Script | Restaurar do zero num ambiente limpo e comparar hashes |

**Regras:**
- Todo bug corrigido ganha um teste que falha antes da correção.
- O login com o Firebase é simulado nos testes: um verificador de token falso injetado no lugar do `firebase-admin`. Nenhum teste chama o Google ou o Tailscale.
- A suíte roda com `docker compose -f docker-compose.test.yml` e por comandos `npm test` e `go test ./...`.

## Consequências

Mais fácil:
- As partes perigosas (arquivos, sincronização, acesso) têm testes dedicados.

Mais difícil:
- Os testes de integração precisam de Docker.
- WebDAV, Windows e Tailscale têm uma parte manual.
