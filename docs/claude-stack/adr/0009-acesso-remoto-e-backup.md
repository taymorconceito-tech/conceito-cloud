# 0009. Acesso remoto pelo Tailscale, links por Funnel sob demanda, backup com restic

Status: aceita | Data: 2026-12-11 | Atualizada em 2026-12-14: destino do backup configurável

## Contexto

O servidor roda num mini PC (ADR 0004) e precisa ser acessado de qualquer lugar pelos dois usuários: navegador, celular, WebDAV e programa de sincronização. O usuário **não quer Cloudflare** e classificou o uso como **pessoal**. O sistema deve ficar **100% privado**, com a exceção de, às vezes, um **link de um dia** para alguém de fora baixar um arquivo. O maior risco do projeto é perder arquivos.

## Opções consideradas

**Acesso:**
1. Cloudflare Tunnel. Recusado pelo usuário; também limita requisições a 100 MB no plano gratuito.
2. Abrir porta no roteador + domínio + HTTPS. Expõe o sistema inteiro à internet.
3. **Tailscale.** Rede privada WireGuard; só aparelhos logados na conta acessam.

**Links para quem não tem Tailscale:**
- A. Funnel sempre ligado.
- B. VPS de retransmissão.
- C. Sem links.
- **Escolhido: C com exceção sob demanda.** O Funnel liga só enquanto houver link ativo.

## Decisão

**Acesso:**
- **Tailscale, plano Personal (gratuito, até 6 usuários)**, uso classificado pelo usuário como pessoal. Se virar uso comercial, troca-se de plano sem mudar o sistema.
- Um serviço `tailscale` no docker-compose (imagem oficial `tailscale/tailscale`, autenticado com `TS_AUTHKEY`, estado em volume).
- **Tailscale Serve** publica `https://<nome>.<tailnet>.ts.net` (porta 443, certificado HTTPS automático) **só dentro da tailnet**, apontando para o nginx (`web`).
- Nenhuma porta do mini PC é aberta no roteador. O nginx não publica porta no host, exceto `127.0.0.1` para manutenção local.
- Cada aparelho (PCs, celulares) instala o app do Tailscale e entra na mesma conta.

**Links temporários (exceção sob demanda):**
- O nginx tem um segundo `server` na porta interna `8443` que atende **apenas** `/s/<token>` (página do link e download) e devolve 404 para todo o resto. Login, API, WebDAV e web nunca passam por ela.
- Um serviço `funil` (sidecar pequeno com acesso ao socket do `tailscaled`, sem acesso ao banco) consulta a cada minuto `GET /internal/links/ativos` na API, que é interna ao compose:
  - **há link ativo e o Funnel está desligado:** roda `tailscale funnel --bg --https=8443 http://web:8443`;
  - **não há link ativo e o Funnel está ligado:** roda `tailscale funnel --https=8443 off`.
- A API não recebe acesso ao Tailscale; só o `funil` tem.
- Endereço do link: `https://<nome>.<tailnet>.ts.net:8443/s/<token>`.
- A porta 8443 aceita no máximo 60 conexões e 20 pedidos por segundo, no total: um abuso derruba os links, e não a rede privada (auditoria de 2026-12-12).
- `web`, `tailscale` e `funil` ficam numa rede do compose que não alcança o banco.
- Padrões: validade de 24 h, máximo de 7 dias, senha opcional, somente download, revogável. Detalhes no ADR 0005.
- Limites conhecidos do Funnel: banda limitada (não divulgada) e domínio `ts.net`. Aceitáveis para um uso eventual.

**Backup:**
- **restic** (0.19.x) num serviço `backup` do compose, todo dia às 03:00:
  - `pg_dump` do PostgreSQL via `restic backup --stdin-from-command`;
  - `DATA_DIR` (arquivos, `.versoes`, `.lixeira`);
  - o `.env` (cifrado no repositório do restic).
- Destino: **disco USB externo** no mini PC. Um segundo destino fora de casa pode ser acrescentado depois, sem mudar nada.
- **Atualização de 2026-12-14:** o backup é opcional e o destino é configurável por `scripts/configurar-backup.sh`: outro disco, **ou** outro servidor por SSH (SFTP do restic), **ou** nenhum. Um destino por vez. No outro servidor, a chave só permite gravar arquivos (`internal-sftp`), e a identidade dele é conferida na primeira vez. Quem tiver essa chave ainda pode apagar as cópias: contra um invasor no servidor da nuvem, só uma cópia desconectada protege.
- Retenção: 7 diários, 4 semanais, 12 mensais.
- `restic check` semanal e um script `scripts/testar-restauracao` que restaura num diretório limpo e compara hashes. Ele roda mensalmente e deixa o resultado num log.
- A senha do repositório restic fica no `.env` **e** anotada fora do mini PC (no gerenciador de senhas de vocês). Sem ela o backup é inútil.

**Mini PC:**
- Linux (Ubuntu Server ou Debian estável) com Docker Engine.
- `restart: unless-stopped` em todos os serviços.
- Recomendado: nobreak simples.

## Consequências

Mais fácil:
- **Superfície de ataque mínima:** fora do período de um link, nada é público.
- Sem limite de tamanho de envio e sem domínio próprio.
- Backup automático, versionado, cifrado e testado.

Mais difícil:
- Todo aparelho precisa do app do Tailscale ligado para acessar.
- O link temporário depende do Funnel: endereço `ts.net` e banda limitada.
- O `funil` tem acesso ao `tailscaled`. É um serviço pequeno e auditável, revisado na etapa de segurança.
- Backup só no disco USB até ser acrescentado um destino fora de casa: um incêndio ou roubo leva os dois. Fica registrado como risco aceito na v1.

## Fontes (acessadas em 2026-12-11)

- Tailscale, planos e uso não comercial do Personal: https://tailscale.com/pricing/ ; https://tailscale.com/kb/1251/pricing-faq ; https://tailscale.com/blog/pricing-v4
- Tailscale Funnel (portas 443/8443/10000, limite de banda não configurável): https://tailscale.com/kb/1223/tailscale-funnel ; https://tailscale.com/docs/reference/tailscale-cli/funnel.md
- restic 0.19.x: https://restic.net/blog/2026-07-05/restic-0.19.1-released/
- Limite de 100 MB da Cloudflare (motivo adicional da recusa): https://developers.cloudflare.com/workers/platform/limits
