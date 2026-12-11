# 0005. API REST, WebDAV próprio e envio com tus

Status: aceita | Data: 2026-12-11

## Contexto

Quatro clientes falam com o servidor: a web (React/PWA), a unidade de rede do Windows ou do Mac (WebDAV), o rclone (WebDAV) e o programa de sincronização (Go). Eles enviam arquivos de vários GB, inclusive de fora de casa pelo Tailscale (ADR 0009), em conexões que podem cair.

## Opções consideradas

- **API:** REST + JSON, ou GraphQL. Escolhido REST: simples, documentável com Swagger e igual ao scalex.
- **Envio:** multipart simples, ou tus (retomável, em pedaços). Escolhido tus: retoma de onde parou depois de uma queda.
- **WebDAV:** biblioteca pronta (`webdav-server` inativo, Nephele alfa) ou implementação própria. Escolhida a implementação própria (ADR 0001).

## Decisão

1. **API REST** em `/api/v1`.
   - JSON com DTOs validados.
   - Erros no formato `{ code, message, details? }` com status HTTP correto.
   - Documentação OpenAPI via `@nestjs/swagger`, desligada em produção.
   - Paginação por cursor nas listagens grandes.
2. **Envio com tus** (`@tus/server` v2 no Nest, em `/api/v1/uploads`).
   - Clientes: `tus-js-client` v4 (web) e um cliente tus em Go (programa de sincronização).
   - Pedaços de 50 MB por padrão: perder a conexão custa no máximo 50 MB de reenvio.
   - Ao concluir, o arquivo sai de `.tmp/` e vai para o destino com a gravação atômica e o versionamento do ADR 0002.
3. **Download** com suporte a `Range` (retomada e streaming de vídeo), `ETag`/`If-None-Match` e `Content-Disposition` seguro.
4. **WebDAV próprio** em `/dav`.
   - Métodos: OPTIONS, PROPFIND (Depth 0 e 1; `infinity` recusado), GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, LOCK e UNLOCK (bloqueio simples em memória, suficiente para o Windows Mini-Redirector e o Office).
   - Autenticação por Basic Auth com **senha de app** (ADR 0003), sempre sobre HTTPS (Tailscale).
   - `DELETE` vai para a lixeira, e `PUT` sobre um arquivo existente cria uma versão.
   - Sem limite de tamanho no servidor. O Windows limita o tamanho de arquivo do WebDAV no registro (`FileSizeLimitInBytes`); o guia de configuração explica como aumentar.
5. **ETag de conteúdo** por arquivo (hash SHA-256 calculado na gravação), que o programa de sincronização usa para detectar mudanças.
6. **Registro de mudanças** (tabela `changes` com sequência crescente): toda criação, alteração, movimento e exclusão gera uma linha. `GET /api/v1/changes?since=<seq>` alimenta o programa de sincronização (ADR 0006).
7. **Links temporários** (`/s/<token>`):
   - Rotas separadas, servidas numa porta própria (ADR 0009), que só sabem entregar o arquivo ou a pasta do link.
   - Token aleatório de 128 bits; validade padrão de 24 h (máximo configurável, padrão de 7 dias).
   - Senha opcional, somente download, revogação a qualquer momento e registro de acessos.

## Consequências

Mais fácil:
- Envios grandes resistem a quedas de conexão.
- O programa de sincronização não precisa varrer a árvore inteira.
- As rotas públicas ficam isoladas do resto.

Mais difícil:
- **WebDAV próprio exige uma bateria de testes:** testes automatizados de protocolo e testes manuais com o Windows (unidade de rede) e com o rclone.

## Fontes (acessadas em 2026-12-11)

- @tus/server v2: https://tus.io/blog/2025/03/25/tus-node-server-v200
- tus-js-client v4: https://www.npmjs.com/package/tus-js-client
