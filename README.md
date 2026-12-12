# Conceito Cloud

Nuvem própria de arquivos: navegador, celular, unidade de rede e pasta sincronizada no Windows. Roda num computador de vocês e só abre para quem está na rede privada do Tailscale ou, sem ele, pelo [túnel SSH](docs/guia-de-instalacao.md#acesso-só-por-ssh) do programa do Windows. Com o Tailscale, há links temporários para quem é de fora.

## Guias

- [Usar a nuvem](docs/guia-de-uso.md): navegador, celular, unidade no Windows e links.
- [Pasta sincronizada no Windows](docs/guia-de-sincronizacao.md): instalar e usar o `conceito-sync`.
- [Instalar no mini PC](docs/guia-de-instalacao.md): servidor, Tailscale, backup, atualização e recuperação.

## Como é feita

| Pasta | O que é |
|---|---|
| `apps/api` | Servidor (NestJS, PostgreSQL): API, envio com retomada, WebDAV e links |
| `apps/web` | Interface (React), que também se instala no celular |
| `packages/shared` | Tipos usados pelos dois |
| `sync` | Programa de sincronização para Windows (Go) |
| `deploy` | nginx, Tailscale, liga e desliga do link público, backup e testes do acesso por SSH |
| `scripts` | Tarefas de administração |

O desenho está em [arquitetura](docs/claude-stack/arquitetura.md), e o porquê de cada escolha, nas [decisões](docs/claude-stack/adr). O que já foi feito e o que falta conferir está em [progresso](docs/claude-stack/progresso.md).

## Desenvolver

Precisa de Docker, Node 26 e Go 1.27. O Codespace do projeto já vem com tudo.

```bash
npm ci
bash scripts/gerar-segredos.sh
docker compose up
```

A interface abre em `http://localhost:5173`. Para entrar sem o Google, ligue o acesso de emergência com `bash scripts/senha-emergencia.sh` e crie um administrador com `bash scripts/criar-usuario.sh voce@exemplo.com "Seu Nome" --admin`.

| Comando | Faz |
|---|---|
| `npm test` | Todos os testes (5 a 10 minutos, com Docker) |
| `npm test -w @conceito/api` | Só os do servidor; `@conceito/web` para os da interface |
| `npm run test:deploy` | nginx, link público, compose, backup e acesso por SSH |
| `npm run test:sync` | Programa de sincronização, contra o servidor de verdade |
| `npm run lint`, `npm run format` | Estilo do código |
| `bash scripts/instalar-servidor.sh` | Instala a nuvem num Ubuntu ou Debian, com acesso só por SSH |
| `bash scripts/gerar-sync.sh` | Gera o `ConceitoCloud-Instalador.exe` em `sync/dist` |
