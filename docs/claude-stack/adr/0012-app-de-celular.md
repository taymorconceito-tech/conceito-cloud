# 0012. App de celular: Capacitor, com o envio em Kotlin

Status: aceita | Data: 2026-12-12 | Complementa: [0011](0011-acesso-por-ssh.md)

## Contexto

O usuário quer que pastas do celular (câmera, WhatsApp) subam sozinhas para a nuvem. A PWA não consegue: o navegador não vigia pastas nem trabalha em segundo plano. O celular também precisa chegar à nuvem sem o Tailscale.

## Decisão

- **Telas** em React, com o Capacitor. **Envio** em Kotlin, com o WorkManager, porque o JavaScript não fica vivo com o celular parado.
- **Módulo `motor`** sem nada do Android: regras, cliente da API e túnel. É testado contra a api e um servidor SSH de verdade.
- **Túnel SSH dentro do app** (JSch e Bouncy Castle), com uma chave por celular, autorizada pelo mesmo `scripts/acesso-ssh.sh` do Windows. Também aceita um endereço https.
- **Login com o Google** pelo navegador, com a mesma troca de código do programa do Windows: o app fica com uma senha de app só dele, cifrada com uma chave do Android Keystore. O Google não aceita login dentro do WebView. Também dá para digitar uma senha de app.
- **Todas as configurações ficam numa página.** A conexão (SSH ou https, uma por vez) pode ser trocada sem sair da conta: o app testa o caminho novo e só guarda se ele chega à mesma nuvem, com a mesma conta.
- **A limpeza do celular é opcional e vem desligada.** Um único lugar do código apaga (`Limpeza.kt`), e só do celular. Cada arquivo é conferido na hora: prazo vencido (5 meses é a sugestão), mesmo SHA-256 no celular e na nuvem, relógios de acordo e, se a pessoa não dispensar, um backup da nuvem feito depois do envio e há menos de 48 horas (`GET /api/v1/backup`). Faltando algo, o arquivo fica.
- **"Apagar agora tudo"** faz as mesmas conferências, sem o prazo, e exige digitar "apagar do celular".
- **APK gerado pelo GitHub Actions**, fora da Play Store, que restringe o acesso a todos os arquivos.

## Consequências

- Na primeira conexão o app aceita a identidade do servidor e a inclui no comando de autorização, que recusa se for outra. Depois, identidade diferente para tudo.
- A ponta do túnel é uma porta aleatória em `127.0.0.1`. Outro app do celular poderia alcançá-la durante o envio, mas ainda precisaria do login da nuvem.
- Duas linguagens no app, e mais um caminho de acesso para manter.
