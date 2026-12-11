# 0007. Configuração e segredos por .env, validados na subida

Status: aceita | Data: 2026-12-11

## Contexto

O docker-compose (ADR 0004) precisa de:
- senhas do banco;
- configuração do Firebase (ADR 0003);
- caminho dos dados;
- chave de autenticação do Tailscale e senha do backup (ADR 0009);
- limites de versões, lixeira e links.

No scalex, o `.env` do front-end acabou versionado no Git com valores.

## Decisão

- **Um `.env` na raiz**, lido pelo docker-compose e repassado a cada serviço só com o que ele precisa. O `.env` fica no `.gitignore`. Um `.env.example` documentado, sem valores reais, vai para o Git.
- **Validação na subida** com `@nestjs/config` + um schema (zod). Variável obrigatória ausente ou inválida faz o servidor **não subir** e dizer qual falta.
- **Segredos** (senha do PostgreSQL, segredo de sessão, hash da senha de emergência, `TS_AUTHKEY` do Tailscale, senha do restic) nunca aparecem em log. Um script `scripts/gerar-segredos` cria valores aleatórios fortes no primeiro uso.
- **Variáveis do front-end** (`VITE_FIREBASE_*`) entram no build da imagem `web`. São públicas por natureza e ficam no `.env`, nunca no código.
- **Padrões seguros:** cookies `Secure`, CORS fechado (mesma origem), Swagger desligado em produção e logs em JSON (pino, como no scalex) sem dados sensíveis.

## Consequências

Mais fácil:
- Um arquivo para configurar tudo.
- Erros de configuração aparecem na subida, não em uso.

Mais difícil:
- O `.env` do mini PC precisa estar no backup, cifrado pelo restic. Sem ele não se recupera o acesso.
