# 0012. App de celular: Capacitor, com o envio em Kotlin

Status: aceita | Data: 2026-12-12 | Complementa: [0011](0011-acesso-por-ssh.md)

## Contexto

O usuário quer que pastas do celular (câmera, WhatsApp) subam sozinhas para a nuvem. A PWA não consegue: o navegador não vigia pastas nem trabalha em segundo plano. O celular também precisa chegar à nuvem sem o Tailscale.

## Decisão

- **Telas** em React, com o Capacitor. **Envio** em Kotlin, com o WorkManager, porque o JavaScript não fica vivo com o celular parado.
- **Módulo `motor`** sem nada do Android: regras, cliente da API e túnel. É testado contra a api e um servidor SSH de verdade.
- **Túnel SSH dentro do app** (JSch e Bouncy Castle), com uma chave por celular, autorizada pelo mesmo `scripts/acesso-ssh.sh` do Windows. Também aceita um endereço https.
- **Login com o Google** pelo navegador, com a mesma troca de código do programa do Windows: o app fica com uma senha de app só dele, cifrada com uma chave do Android Keystore. O Google não aceita login dentro do WebView. Também dá para digitar uma senha de app.
- **Só copia.** Não há código que apague ou altere arquivos do celular. A limpeza após 5 meses fica para depois de haver backup no servidor ([plano](../plano-2026-12-12-app-celular.md), seção 5).
- **APK gerado pelo GitHub Actions**, fora da Play Store, que restringe o acesso a todos os arquivos.

## Consequências

- Na primeira conexão o app aceita a identidade do servidor e a inclui no comando de autorização, que recusa se for outra. Depois, identidade diferente para tudo.
- A ponta do túnel é uma porta aleatória em `127.0.0.1`. Outro app do celular poderia alcançá-la durante o envio, mas ainda precisaria do login da nuvem.
- Duas linguagens no app, e mais um caminho de acesso para manter.
