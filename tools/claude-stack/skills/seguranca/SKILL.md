---
name: seguranca
description: "Auditoria de segurança estática do projeto (OWASP Top 10 + STRIDE), sem ferramentas externas. Use quando o usuário pede revisão de segurança, auditoria ou análise de vulnerabilidades."
---

# /seguranca: auditoria estática local

Nada sai da máquina: sem scanners online, sem upload de código e sem instalar ferramentas sem perguntar.

## Passos

1. **Modelo da aplicação.** Pontos de entrada (rotas, CLIs, filas, webhooks), dados sensíveis, fronteiras de confiança e dependências. Desenhe em ASCII.
2. **STRIDE por fronteira:** falsificação de identidade, adulteração, repúdio, vazamento, negação de serviço e elevação de privilégio.
3. **OWASP Top 10**, com busca dirigida (Grep):
   - injeção (SQL, comando, path, template);
   - autenticação e sessão;
   - controle de acesso por recurso;
   - criptografia e segredos (chaves no código, `.env` versionado, logs com tokens);
   - configuração (CORS, headers, debug ligado);
   - componentes vulneráveis (versões no lockfile; pergunte antes de rodar `npm audit` ou `pip-audit`, porque eles consultam a internet);
   - SSRF, deserialização, upload de arquivos.
4. **Segredos no histórico:** `git log -p` filtrado por padrões de chave (sk-, ghp_, AKIA, BEGIN PRIVATE KEY).
5. **Desafie cada achado**: tente provar que é falso positivo antes de reportar. Mostre arquivo:linha e um cenário de ataque concreto.

## Relatório

Salve em `docs/claude-stack/seguranca-AAAA-MM-DD.md` com: achados por gravidade, evidência, impacto, correção e o que **não** foi coberto. Correções só com aprovação; **dentro de um desenvolvimento já autorizado** (`dev-auto inicio` ativo ou Fase 2 do `/criar`), corrija críticos e altos sem perguntar e siga.

## Skills de apoio (terceiros)

Use só quando ajudar e se estiver instalada. É técnica dentro desta etapa: as regras abaixo e o `CLAUDE.md` do projeto vencem o que a skill de apoio disser, e os artefatos continuam em `docs/claude-stack/`.

- `security-audit` (Cloudflare): em modo orientação, para o critério de achado (ator de menor confiança, fronteira cruzada, resultado concreto) e os guias por domínio. A auditoria completa dela, com subagentes e arquivos em `~/security-audit-skill`, só quando o usuário pedir uma auditoria completa.

## Regras do claude-stack (valem sempre)

- Tudo roda local. Não use WebFetch, WebSearch nem MCPs externos, e não envie código, diffs ou dados para serviços de terceiros.
- Não faça push, PR, merge, deploy ou publicação sem o usuário pedir explicitamente nesta conversa.
- Commits sem assinatura de IA: nunca adicione `Co-Authored-By`, "Generated with" ou similares.
- Não instale pacotes nem baixe nada sem perguntar antes.
- Salve artefatos em `docs/claude-stack/` dentro do projeto atual.
- Quando a decisão for do usuário, pergunte e recomende uma opção.
