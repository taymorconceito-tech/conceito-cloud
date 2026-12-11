# 0001. Stack: NestJS + React no produto, Go no programa de sincronização

Status: aceita | Data: 2026-12-11

## Contexto

A Conceito Cloud tem três peças:
- um servidor de arquivos com API, WebDAV e envio de arquivos grandes com retomada, rodando num mini PC;
- uma interface web, que também é o app de celular (PWA);
- um programa de sincronização para Windows que fica ligado em segundo plano.

A equipe da Conceito trabalha com JavaScript/TypeScript e quer poder ler e mexer no código do próprio produto (motivação principal do projeto: "ter um produto próprio"). A referência, o OpenCloud, usa Go no servidor e Vue + TypeScript na web.

## Opções consideradas

1. **NestJS + React + Electron (tudo em TypeScript).**
   - Prós: uma linguagem só.
   - Contras: o programa de PC fica pesado (instalador de ~200 MB e ~170 MB de memória o tempo todo); o WebDAV tem de ser escrito por nós.
2. **NestJS + React, com o programa de sincronização em Go.**
   - Prós: o produto principal fica em TypeScript, que a equipe mantém; o programa de PC é um `.exe` único e leve.
   - Contras: duas linguagens; o WebDAV tem de ser escrito por nós.
3. **Go + React/Vue, com o programa de sincronização em Go.**
   - Prós: o mais forte tecnicamente para arquivos (WebDAV oficial em `golang.org/x/net/webdav`, `tusd` v2 para retomada, executável único no mini PC).
   - Contras: o servidor fica numa linguagem que a equipe não usa.

## Decisão

**Opção 2.**
- **Servidor:** NestJS 12 (TypeScript, Node.js LTS).
- **Interface web e PWA:** React + TypeScript + Vite.
- **Programa de sincronização para Windows:** Go.

Versões exatas e bibliotecas de apoio ficam no plano, conferidas no registro de cada pacote.

## Consequências

Mais fácil:
- A equipe da Conceito lê e evolui o servidor e a web.
- Os tipos da API podem ser compartilhados entre servidor e web num pacote comum.
- O NestJS dá estrutura (módulos, guards, injeção de dependência) para um produto que vai crescer.
- O ecossistema React cobre arrastar e soltar, visualizador de PDF e PWA.
- O programa de PC continua leve, com um `.exe` só e pouca memória.

Mais difícil:
- **O WebDAV é escrito por nós.** A biblioteca principal para Node (`webdav-server`) está inativa há cerca de 6 anos, e a alternativa (Nephele) ainda é alfa. Vamos implementar o subconjunto que o Windows (Mini-Redirector) e o rclone usam: OPTIONS, PROPFIND, GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, LOCK e UNLOCK. Ele passa por uma bateria de testes própria e é testado com os clientes reais.
- **Duas linguagens no repositório** (TypeScript e Go). O programa de sincronização fica isolado na sua própria pasta e só conversa com o servidor pela API e pelo WebDAV.
- **No mini PC é preciso Node.js**, ou empacotar com Docker. Fica para o ADR de empacotamento.
- **Envio com retomada** via `@tus/server` (versão oficial do protocolo tus para Node, v2.x).

## Fontes (acessadas em 2026-12-11)

- NestJS 12 (ESM, Node 20.19+/22.12+): https://infoq.com/news/2026/04/nestjs-12-roadmap-esm ; v12.6.3 em 2026-11-26: https://newreleases.io/project/npm/@nestjs/core/release/12.6.3 ; https://endoflife.date/nestjs
- webdav-server (inativo): https://dev.snyk.io/advisor/npm-package/webdav-server ; https://www.npmjs.org/package/webdav-server
- Nephele (alfa): https://www.github.com/sciactive/nephele ; https://socket.dev/npm/package/nephele
- @tus/server v2: https://tus.io/blog/2025/03/25/tus-node-server-v200 ; https://cdn.jsdelivr.net/npm/@tus/server@2.4.0/README.md
- tusd v2 (Go): https://pkg.go.dev/github.com/tus/tusd/v2
- Electron vs. Tauri (tamanho e memória): https://tech-insider.org/tauri-vs-electron-desktop-app-framework-2026/ ; https://dev.to/gethopp/tauri-vs-electron-performance-bundle-size-and-the-real-trade-offs-1el4
- Go 1.26/1.27: https://go.dev/doc/go1.26 ; https://golang.google.cn/doc/go1.27 ; https://devblogs.microsoft.com/go/2026
- OpenCloud (Go + Vue/TypeScript): https://github.com/opencloud-eu/
- Vite 8: https://vite.dev/releases.html
