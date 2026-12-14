# Plano: app de celular com envio automático de pastas

Data: 2026-12-12 | Status: envio e limpeza escritos; falta provar num celular | Base: [arquitetura](arquitetura.md), [ADR 0005](adr/0005-api-webdav-upload.md) (API e envio), [ADR 0009](adr/0009-acesso-remoto-e-backup.md) (backup), [ADR 0012](adr/0012-app-de-celular.md) (decisões do app)

## 1. Objetivo

Escolher pastas do celular (câmera, imagens do WhatsApp e outras) e mandar sozinho para a nuvem o que aparecer nelas. Depois de um prazo, liberar o espaço no celular, deixando o arquivo só na nuvem.

A PWA atual não consegue fazer isso: o navegador não deixa um site vigiar pastas nem trabalhar em segundo plano. Este plano revê o "fora do escopo" do [design doc](ideia-2026-12-11-conceito-cloud.md), que excluía app de celular.

**Fora da primeira versão:** baixar da nuvem para o celular, sincronizar nos dois sentidos, navegar pelos arquivos (a PWA já faz), iPhone e Play Store.

## 2. Decisões

| Assunto | Decisão | Motivo |
|---|---|---|
| Transporte | API da nuvem (`/api/v1`, envio tus), e não cópia de arquivos por SSH | Já retoma envios, registra no banco, guarda versões e usa senha revogável |
| Caminho até o servidor | Túnel SSH dentro do app, como no programa do Windows ([ADR 0011](adr/0011-acesso-por-ssh.md)), ou um endereço https | Dispensa o Tailscale no celular, e a nuvem continua fechada para a internet |
| Login | Senha de app, guardada com o Android Keystore | Já existe no servidor, e dá para cancelar só a do celular perdido |
| Tecnologia | Capacitor 9 + React nas telas, Kotlin no envio | Ver abaixo |
| Distribuição | APK assinado por nós | A Play Store restringe o acesso a todos os arquivos |

### Por que Capacitor com uma parte em Kotlin

O app não precisa ser Android puro, e as telas não serão: usam o React, o Tailwind e os tipos de `packages/shared`. O envio em segundo plano, porém, precisa ser nativo em qualquer tecnologia, porque a tela (e o JavaScript dela) não fica viva com o celular parado.

| Opção | A favor | Contra |
|---|---|---|
| **Capacitor + Kotlin** (escolhida) | Aproveita o que a web já usa; a parte nativa fica pequena e isolada | Duas linguagens no app |
| React Native / Expo | Telas nativas | Outro jeito de fazer telas, e o envio seria em Kotlin do mesmo jeito |
| Kotlin puro | Uma linguagem só | Não aproveita nada da web; a equipe trabalha com TypeScript |

## 3. Configurações e padrões

| Configuração | Padrão | Opções |
|---|---|---|
| Pastas | nenhuma; sugere Câmera e WhatsApp Imagens | qualquer pasta do armazenamento |
| Destino de cada pasta | `Pessoal/Celular/<pasta>` | qualquer pasta da nuvem; avisa que `Empresa` é vista por todos |
| O que já existia na pasta | enviar tudo | só o que for novo |
| Quando enviar | celular parado | celular parado, só carregando, a qualquer momento |
| Rede | só Wi-Fi | Wi-Fi e dados móveis |
| Apagar do celular | **5 meses** depois do envio confirmado | prazo por pasta, ou nunca |

"Parado" quer dizer **tela apagada há pelo menos 5 minutos**. O botão **Enviar agora** ignora essa regra e a de carregamento, mas pergunta antes de usar dados móveis.

Pastas sugeridas: `DCIM/Camera` e `Android/media/com.whatsapp/WhatsApp/Media/WhatsApp Images`. Subpastas são opcionais; as do WhatsApp `Sent` e `Private` vêm desligadas.

## 4. Envio

### Estados de cada arquivo

`novo → aguardando → enviando → enviado → liberado (apagado do celular)`, com desvio para `erro` (tenta de novo) e `ignorado`.

O estado fica num banco SQLite do app (Room): pasta, caminho, tamanho, data, SHA-256, id e ETag do item na nuvem, data do envio confirmado e endereço do envio em andamento.

### Passos

1. **Procurar** arquivos novos ou alterados por tamanho e data. Ignorar temporários (`.pending-*`, `.trashed-*`, ocultos) e o que mudou há menos de 1 minuto.
2. **Calcular o SHA-256** do arquivo.
3. **Enviar** para `/api/v1/uploads` em pedaços, com `espacoId`, `pastaId`, `nome`, `mtime` e `etag` vazia, que significa "não deve existir".
4. **Confirmar:** a resposta traz `X-Conceito-Item` e `X-Conceito-Etag`. A ETag de um arquivo é o SHA-256 dele. Só vira `enviado` se for igual ao calculado no celular.

A versão de teste envia um arquivo por vez. Se as medições do M3 mostrarem que vale, passa a enviar vários.

### Casos de borda

| Caso | Tratamento |
|---|---|
| Já existe na nuvem com o mesmo nome (412) | Compara a ETag. Igual: marca como enviado, sem reenviar. Diferente: envia como `Nome (2).jpg` |
| App reinstalado ou celular trocado | O caso acima reconhece o que já está lá. O prazo para apagar recomeça |
| Arquivo editado no celular depois de enviado | Envia com a ETag conhecida; o anterior vira versão. O prazo recomeça |
| Arquivo mudou durante o envio | O hash não confere: não é confirmado, e vai de novo |
| Conexão caiu | Retoma de onde parou. O servidor guarda o envio incompleto por 7 dias |
| Sem o servidor, 502, página de login de Wi-Fi | Tratado como "sem conexão", **nunca** como "não existe na nuvem". Avisa depois de 24 h |
| Senha de app revogada (401) | Para tudo e avisa. Não insiste: 5 falhas bloqueiam por 15 minutos |
| Nuvem sem espaço | Para, avisa e tenta no dia seguinte |
| Nome que a nuvem recusa (`a:b.jpg`) | Troca o caractere por `_` e mostra na lista |
| Arquivo excluído na nuvem | Não reenvia e **não apaga** do celular |
| Nuvem restaurada de um backup (`geracao` mudou) | Confere de novo tudo o que está como `enviado` e reenvia o que faltar |

## 5. Limpeza do celular

É a parte que pode perder arquivos. Na dúvida, o app **não apaga**.

Um arquivo só é apagado se **todas** as condições valerem na hora de apagar:

1. Passou o prazo da pasta, contado **do envio confirmado**. Contar da data da foto apagaria fotos antigas logo no primeiro dia.
2. O arquivo no celular ainda tem o mesmo SHA-256 de quando foi enviado, recalculado na hora.
3. `GET /api/v1/itens/:id` responde agora, e a ETag é esse mesmo SHA-256.
4. O último backup bem-sucedido **começou depois** do envio, e tem menos de 48 horas.

E também (decisões do Lucas em 2026-12-14):
- A limpeza **vem desligada**. Ao ligar, o app sugere 5 meses, e o prazo vale para todas as pastas.
- A condição 4 pode ser dispensada, com um aviso, por quem não usa backup.
- **Apagar agora tudo** ignora o prazo, mas não as outras condições, e exige digitar "apagar do celular".
- Se o relógio do celular diferir do da nuvem em mais de 10 minutos, nada é apagado.
- O histórico mostra o que foi apagado e quando.

As confirmações por quantidade, previstas antes, saíram: quem liga já confirma, e cada arquivo é conferido.

## 6. Mudanças no servidor

Poucas, porque a API já faz quase tudo:

1. **Situação do backup:** `GET /api/v1/backup`, com o início e o fim do último backup bem-sucedido. O `backup.sh` hoje grava só o fim; passa a gravar também o início. O volume `backup-estado` entra na `api` só para leitura.
2. **Dockerfiles:** o novo `apps/celular` entra nos workspaces do npm, e as imagens da `api` e do `web` precisam continuar construindo.

Para depois: uma senha de app que **só envia**, sem ver, baixar nem apagar. A senha atual dá acesso a tudo o que a pessoa vê.

## 7. Limites do Android

| Limite | O que fazer |
|---|---|
| O sistema decide quando rodar tarefas em segundo plano, e cada execução é curta | WorkManager a cada 15 minutos, no mínimo, e envio em pedaços que continua na execução seguinte |
| Fabricantes encerram apps para poupar bateria | Na configuração inicial, pedir a liberação da otimização de bateria e mostrar o caminho no OnePlus |
| Ler e apagar na pasta do WhatsApp exige "acesso a todos os arquivos" | Pedir com explicação. O app só toca nas pastas escolhidas |
| O Android pode esconder a localização das fotos de apps sem permissão | Pedir `ACCESS_MEDIA_LOCATION` e conferir no M0 que a foto chega idêntica, com o GPS |
| Com uma VPN ligada, o Wi-Fi pode ser visto de outro jeito | Conferir no M0 se a regra "só Wi-Fi" funciona |
| Apps feitos para o Android 17 pedem mais uma permissão para chegar à rede local | O app mira o Android 16 por enquanto |
| **Registro de desenvolvedor:** exigido no Brasil desde 30/09/2026 | Ver abaixo |

**Registro de desenvolvedor.** O Google anunciou que, no Brasil, apps de desenvolvedores não registrados só se instalam por ADB (cabo) ou por um "fluxo avançado". Há fonte dizendo que, por enquanto, a regra só vale para instalações feitas por algumas lojas, e que a ampliação vem em 2027. O M0 confere no aparelho. Para poucos celulares, instalar por ADB resolve; para mais gente, vale registrar o app.

## 8. Testes

| Área | Como |
|---|---|
| Regras de envio e de limpeza | Testes em Kotlin, sem aparelho. Cada condição da seção 5 tem um teste em que só ela falha, e nada pode ser apagado |
| Cliente da API | Contra o servidor de verdade, como o `sync` já faz: retomada, 412, 401, sem conexão, nuvem restaurada |
| Telas | Vitest, como em `apps/web` |
| Situação do backup | Teste da `api` e do `backup.sh` |
| Aparelho real | OnePlus: uma noite parado, Wi-Fi caindo, celular reiniciado, 1.000 fotos e um vídeo de mais de 1 GB |

## 9. Passos

**Antes de começar:** a nuvem precisa estar no ar, e o celular, alcançar o SSH do servidor.

### M0. Provar o que é incerto
1. App mínimo que, com o celular parado, envia uma foto pelo túnel. Confere instalação do APK, acesso à pasta do WhatsApp, foto idêntica com GPS e regra de Wi-Fi. *Pronto quando* funcionar uma noite inteira num OnePlus. **Se falhar, o plano é revisto aqui**, antes do resto.
2. Registrar a decisão num ADR novo (0012).

### M1. Base
3. `apps/celular`: Capacitor, React, módulo Kotlin, lint e testes. *Pronto quando* as imagens da `api` e do `web` continuam construindo.
4. Entrar com endereço, e-mail e senha de app; guardar no Keystore; sair.

### M2. Envio
5. Banco local e busca de arquivos novos.
6. Cliente da API em Kotlin, com envio retomável e confirmação por SHA-256.
7. Casos de borda da seção 4.
8. Agendamento: parado, carregando, rede e **Enviar agora**.

### M3. Telas e uso real
9. Escolher pastas, destinos e regras.
10. Andamento, erros, histórico e avisos.
11. Uma semana de uso real, **sem limpeza**. Medir velocidade e bateria, e acertar o número de envios simultâneos.

### M4. Limpeza
Só depois do M3 e com um disco de backup no servidor.

12. Situação do backup no servidor.
13. Regras da seção 5, primeiro em modo de simulação, que só lista o que apagaria.
14. Ligar a limpeza, com a confirmação da primeira vez.

### M5. Entrega
15. APK assinado, com a chave guardada fora do repositório, guia de instalação e aviso de versão nova.

O M3 já entrega um app útil: tudo é enviado sozinho e nada é apagado.

## 10. Riscos

| Risco | Como é reduzido |
|---|---|
| Apagar a única cópia de uma foto | As quatro condições da seção 5, a simulação e a limpeza só com backup |
| O Android não rodar o envio na hora certa | Provado no M0; **Enviar agora** e aviso quando atrasar |
| Celular perdido ou roubado | Cancelar a senha de app na nuvem; no futuro, senha que só envia |
| O Raspberry (4 GB, com outros serviços) ficar lento com muitos envios | Poucos envios simultâneos e medição no M3 |
| Manutenção a cada versão do Android | Parte nativa pequena e coberta por testes |

## 11. A confirmar com o Lucas

1. "Parado" como tela apagada há 5 minutos está certo?
2. Os vídeos do WhatsApp também devem ser enviados?
3. Quem vai usar o app: só você ou também o sócio?

## Fontes (acessadas em 2026-12-12)

- Registro de desenvolvedor: https://developer.android.com/blog/posts/android-developer-verification-rolling-out-to-all-developers-on-play-console-and-android-developer-console ; alcance atual (fonte de terceiros): https://primetestlab.com/blog/sideload-apk-after-developer-verification
- Acesso a todos os arquivos: https://developer.android.com/training/data-storage/manage-all-files
- Tarefas em segundo plano: https://developer.android.com/develop/background-work/background-tasks/persistent/getting-started/define-work
- Capacitor 9.2.0: https://registry.npmjs.org/@capacitor/core/latest
