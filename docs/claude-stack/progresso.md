# Progresso — conceito-cloud (/criar)

**Objetivo:** nuvem própria de arquivos para a empresa, substituindo o Google Drive. Nextcloud e OpenCloud (opencloud-eu/opencloud) servem só de referência; a aplicação é nossa.
**Usuários:** dono + sócio, compartilhando arquivos.
**Requisito:** acesso de qualquer lugar do mundo.
**Path:** C:\Users\taymo\projects\conceito-cloud (remoto: github.com/taymorconceito-tech/conceito-cloud, via SSH)

**Kanban:** https://claude.ai/artifact/Jpxcf5WMGymyHszc6E2tNN (artifact 905d9696-1c85-47ec-afdf-94ade13ad65b, coleção `cards`, colunas backlog/todo/doing/review/done). Atualizar os cartões a cada etapa.

## Etapa atual
2. Decisões de arquitetura (Fase 1)

## Etapas
- [x] 0. Setup
- [x] 1. Design doc (aprovado 2026-12-11)
- [ ] 2. Decisões de arquitetura (ADRs)
- [ ] 3. Plano
- [ ] 4. Implementação
- [ ] 5. QA
- [ ] 6. Segurança
- [ ] 7. Revisão
- [ ] 8. Entrega

## Decisões
- Não usar o Nextcloud; construir uma aplicação própria tendo Nextcloud e OpenCloud como referência.
- Motivação: ter um produto próprio (não custo nem espaço).
- Usos a cobrir: navegador, pasta no PC, celular e links para clientes.
- Sem edição de documentos no navegador.
- Caminho A: servidor e interface web próprios, celular via PWA, pasta no PC via WebDAV. App de sincronização próprio fica para a v2.
- Hospedagem: local durante o desenvolvimento; depois um mini PC da empresa.
- Escopo: v1 + v2 juntas (programa de sincronização próprio para Windows + histórico de versões).
- ADR 0001: NestJS 12 + React (Vite, TS) no servidor e na web; programa de sincronização em Go. Equipe sabe TypeScript. WebDAV escrito por nós.
- ADR 0002: arquivos com os nomes reais no disco; .versoes, .lixeira e .tmp separados; gravação atômica.
- ADR 0004: PostgreSQL + TypeORM (migrações como no scalex); tudo em docker-compose (db, api, web nginx); só o nginx publica porta.
- ADR 0003: login via Firebase Auth com Google no modelo do scalex, com lista de autorizados (sem criar usuário), troca do ID token por sessão em cookie, firebase-admin só com o ID do projeto; acesso de emergência e senhas de app.

## Premissas
- Ver docs/claude-stack/ideia-2026-12-11-conceito-cloud.md (aprovado).

## Pendências
- Ambiente local: Docker Desktop (com WSL 2), Node.js LTS e Go não instalados (necessários para a stack). Python não instalado; symlinks indisponíveis (sem Modo de Desenvolvedor). Os scripts bin/ do claude-stack (modo-auto, dev-auto) dependem de Python.
