# 0013. O Tailscale dentro do app de celular

Status: em teste | Data: 2026-12-14 | Complementa: [0012](0012-app-de-celular.md)

## Contexto

Fora de casa o app não chega ao servidor: a internet de casa não recebe conexões de fora. O usuário não quer abrir dois apps (o Tailscale e a Conceito Cloud), e o servidor já está no Tailscale.

## Opções consideradas

1. **`tsnet`, a biblioteca do Tailscale, dentro do app.** Escolhida.
2. Abrir a porta 22 no roteador. Expõe o SSH à internet e depende de IPv6 nas duas pontas.
3. Servidor alugado como ponte. Mensalidade e mais uma máquina para cuidar.
4. Cloudflare Tunnel: a Cloudflare consegue ler os arquivos. iroh: a versão para Android está atrasada. NetBird: no Android, tudo passa pelos servidores deles.

## Decisão

- `apps/celular/tailnet` (Go) vira `tailnet.aar` com o gomobile. O Kotlin pede uma porta em `127.0.0.1` que leva à porta 22 do servidor, e o **mesmo túnel SSH** de antes passa por ela. A chave do celular e a identidade do servidor continuam valendo.
- Não usa a VPN do Android: só a Conceito Cloud passa por ali, e o celular pode ter outra VPN ligada.
- Na primeira vez a pessoa entra na conta do Tailscale pelo navegador. **Nenhuma chave do Tailscale vai no APK.**
- A rede fica ligada só durante o uso, mais um minuto. Cada porta aceita uma conexão só, e ninguém da rede do Tailscale abre conexão com o celular (`ShieldsUp`).
- O envio de registros ao Tailscale fica desligado.
- O Android não deixa o Go listar as interfaces de rede ([tailscale#17311](https://github.com/tailscale/tailscale/issues/17311)): o Kotlin as informa, pelo mesmo encaixe que o app oficial usa.

## Consequências

- O APK cresce, e atualizar o Tailscale do app exige gerar um APK novo.
- A chave deste celular no Tailscale fica nos arquivos privados do app, sem a cifra do Keystore.
- As chaves do Tailscale vencem (180 dias, por padrão). A do celular pede um login novo; a do **servidor** precisa ter o vencimento desligado no painel do Tailscale, ou o acesso para.
- O Tailscale não promete suporte à `tsnet` no Android.
