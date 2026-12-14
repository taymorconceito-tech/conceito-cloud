# Instalar a nuvem no mini PC

Para quem cuida do servidor. Você vai precisar de um teclado e um monitor só no começo; depois dá para fazer tudo pelo SSH.

**O que ter em mãos**

- Um mini PC de 64 bits, com 8 GB de memória ou mais.
- Um disco para os arquivos (pode ser o próprio disco do sistema, se couber).
- Um disco USB só para o backup, de preferência com o dobro do tamanho dos arquivos.
- Um nobreak simples. Queda de energia é o que mais estraga disco.
- Um gerenciador de senhas, para guardar a senha do backup **fora** do servidor.

**Vão usar só por SSH, sem o Tailscale?** Faça o passo 1 e vá direto para [Acesso só por SSH](#acesso-só-por-ssh). Lá, um instalador faz quase tudo.

## 1. Linux

1. Instale o [Ubuntu Server](https://ubuntu.com/download/server) 26.04 LTS ou 24.04 LTS. Marque **Install OpenSSH server**. **Não** instale o Docker oferecido pelo instalador (snap).
2. Na BIOS, ligue a opção de voltar sozinho depois de faltar energia. O nome varia: "Restore on AC Power Loss", "After Power Failure".

## 2. Docker

Comandos da [página oficial](https://docs.docker.com/engine/install/ubuntu/):

```bash
sudo apt update
sudo apt install ca-certificates curl git
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
sudo tee /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: $(. /etc/os-release && echo "${UBUNTU_CODENAME:-$VERSION_CODENAME}")
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF
sudo apt update
sudo apt install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo usermod -aG docker $USER
```

Saia e entre de novo no terminal. Confira com `docker run --rm hello-world`.

## 3. Discos

Veja os discos e descubra qual é qual pelo tamanho:

```bash
lsblk -o NAME,SIZE,MODEL,FSTYPE,MOUNTPOINT
```

**Cuidado: formatar apaga tudo o que há no disco.** Nos comandos abaixo, `sdX` é o disco USB. Troque pelo nome certo e confira duas vezes.

```bash
sudo mkfs.ext4 -L backup /dev/sdX
sudo mkdir -p /mnt/backup
echo 'LABEL=backup /mnt/backup ext4 defaults,nofail,x-systemd.before=docker.service 0 2' | sudo tee -a /etc/fstab
```

Se os arquivos também ficarem num disco separado, repita com `-L dados`, `/mnt/dados` e a linha correspondente no `fstab`. Depois:

```bash
sudo systemctl daemon-reload
sudo mount -a
findmnt /mnt/backup          # tem de aparecer o disco; se não aparecer nada, não siga
sudo mkdir -p /mnt/dados/conceito
sudo chown 1000:1000 /mnt/dados/conceito
```

**Como as pessoas vão chegar à nuvem?** Há dois jeitos, e dá para mudar depois:

- **Tailscale** (passo 4): serve a computadores, celulares e links para quem é de fora.
- **Só SSH**: serve a computadores Windows com o nosso programa. Não há celular nem links para quem é de fora. Siga [Acesso só por SSH](#acesso-só-por-ssh) em vez dos passos 4 a 6.

## 4. Tailscale: a conta

1. Crie a conta em [tailscale.com](https://tailscale.com), entrando com o Google.
2. No painel, em [**DNS**](https://console.tailscale.com/admin/dns):
   - se quiser um endereço mais fácil de lembrar, clique em **Rename tailnet** e escolha um dos nomes sorteados. Faça isso **agora**: trocar depois muda o endereço da nuvem;
   - confira se o **MagicDNS** está ligado;
   - em **HTTPS Certificates**, clique em **Enable HTTPS**. O painel avisa que o nome do servidor fica num registro público de certificados. Só o nome é público, não o acesso.
3. Em [**Keys**](https://console.tailscale.com/admin/settings/keys), clique em **Generate auth key**. Não marque **Ephemeral** nem a opção de reutilizar. Copie a chave (`tskey-auth-…`).
4. Para os links temporários: em [**Access controls**](https://console.tailscale.com/admin/acls), abra a seção **Funnel** e clique em **Add Funnel to policy**. Isso só permite: a nuvem liga o Funnel quando existe um link ativo e o desliga depois.
5. Para o sócio: em [**Users**](https://console.tailscale.com/admin/users), **Invite external users**.

O endereço da nuvem será `https://conceito.<sua-rede>.ts.net`. O `<sua-rede>` aparece na página **DNS**.

## 5. Firebase: o login com o Google

1. No [console do Firebase](https://console.firebase.google.com), crie um projeto. Não precisa do Google Analytics.
2. Em **Authentication**, **Sign-in method**, ative o **Google**.
3. Em **Authentication**, **Settings**, **Authorized domains**, adicione `conceito.<sua-rede>.ts.net`.
4. Em **Project settings**, **Your apps**, registre um app **Web**. Dele saem quatro valores: `apiKey`, `authDomain`, `projectId` e `appId`.

Sem o Firebase a nuvem sobe, mas só o [acesso de emergência](#8-acesso-de-emergência) funciona.

## 6. A nuvem

```bash
git clone <endereço do repositório> ~/conceito-cloud
cd ~/conceito-cloud
bash scripts/gerar-segredos.sh
grep BACKUP_SENHA .env
```

**Anote agora a senha do backup no gerenciador de senhas.** Se o mini PC quebrar ou for roubado, é ela que abre o backup. Sem ela, os arquivos estão perdidos.

Edite o `.env` com `nano .env`:

| Linha | Valor |
|---|---|
| `COMPOSE_FILE`, `COMPOSE_PROFILES` | tire o `#` da frente das duas |
| `DATA_DIR` | `/mnt/dados/conceito` |
| `BACKUP_DIR` | `/mnt/backup` |
| `TS_AUTHKEY` | a chave do passo 4 |
| `VITE_FIREBASE_*` | os quatro valores do passo 5 |
| `LINKS_URL` | `https://conceito.<sua-rede>.ts.net:8443` |

Crie o repositório do backup (só desta vez) e suba tudo. A primeira vez demora alguns minutos:

```bash
docker compose build
docker compose run --rm backup iniciar
docker compose up -d
docker compose ps
```

Todos devem ficar `healthy`, menos o `funil`, que não tem essa marca. O `backup` fica em `starting` até terminar a primeira cópia.

Autorize as pessoas. Só estes e-mails entram:

```bash
bash scripts/criar-usuario.sh voce@exemplo.com "Seu Nome" --admin
bash scripts/criar-usuario.sh socio@exemplo.com "Nome do Sócio"
```

Para cortar o acesso de alguém na hora, em todos os aparelhos (os arquivos ficam):

```bash
bash scripts/criar-usuario.sh --desativar socio@exemplo.com
```

**Por último, no painel do Tailscale:**

1. Em [**Machines**](https://console.tailscale.com/admin/machines), abra o menu do `conceito` e clique em **Disable key expiry**. **Não pule:** sem isso, o servidor sai da rede sozinho depois de 180 dias.
2. No `.env`, apague o valor de `TS_AUTHKEY`. Ele já foi usado.

## 7. Conferir

- [ ] No celular, **fora do Wi-Fi** e com o Tailscale ligado, a nuvem abre e o login com o Google funciona.
- [ ] Com o Tailscale **desligado**, ela não abre.
- [ ] Um [link temporário](guia-de-uso.md#mandar-um-arquivo-para-alguém-de-fora) abre num aparelho sem Tailscale. Depois de cancelado, em até 1 minuto o endereço para de responder.
- [ ] `docker compose exec backup backup estado` mostra o backup feito.
- [ ] `bash scripts/testar-restauracao.sh` diz "a restauração funciona".
- [ ] Desligue o mini PC da tomada e ligue de novo: tudo volta sozinho.
- [ ] A senha do backup está no gerenciador de senhas.

Para cada pessoa, o próximo passo é o [guia de uso](guia-de-uso.md).

## Acesso só por SSH

Para usar sem o Tailscale. O programa do Windows abre sozinho um túnel SSH até o servidor, com uma chave que só chega à nuvem: ela não dá terminal nem acesso a outra coisa do servidor.

### Instalar

Antes, com o Linux do passo 1 já no ar:

- **Firebase:** faça o passo 5, com `localhost` no lugar do endereço do Tailscale em **Authorized domains**. Deixe à mão o bloco `firebaseConfig`, que aparece em **Project settings**, **Your apps**.
- **Backup (opcional):** prepare outro disco como no passo 3, ou tenha à mão o acesso SSH a outro servidor. Pode ficar para depois.

No servidor:

```bash
sudo apt update && sudo apt install -y git
git clone https://github.com/taymorconceito-tech/conceito-cloud.git ~/conceito-cloud
cd ~/conceito-cloud
bash scripts/instalar-servidor.sh
```

Ele instala o Docker, gera as senhas, pergunta o que precisa (pasta dos arquivos, Firebase, backup, e-mails de quem entra) e põe a nuvem no ar. O servidor também deixa de dormir sozinho. Para terminar algo que ficou para depois, rode de novo: o que já foi feito é mantido.

**Anote a senha do backup no gerenciador de senhas**, fora do servidor. Sem ela, o backup não abre:

```bash
grep BACKUP_SENHA .env
```

Teste primeiro dentro da empresa, com o IP do servidor na rede. O instalador o mostra no fim. Deixe esse IP fixo no roteador (a opção costuma se chamar "reserva de DHCP").

### Usar de qualquer lugar

1. **Veja se a sua internet aceita.** Na página do roteador, procure o IP da internet (**WAN**) e compare com o que aparece em [ifconfig.me](https://ifconfig.me), aberto na empresa.
   - **Iguais:** siga.
   - **Diferentes:** o provedor divide um IP entre vários clientes (CGNAT), e ninguém de fora chega ao servidor. Peça um **IP público** ao provedor, ou use o Tailscale.
2. **Feche o login por senha do SSH.** O instalador já fez isso para quem vem da internet; dentro da rede a senha continua valendo. Confira com `bash scripts/fechar-senha-ssh.sh`, que tem de dizer que o SSH não aceita senha vinda da internet. **Se não disser, não siga.** Depois rode `sudo bash scripts/so-app-na-internet.sh`: pela internet passa a entrar só o usuário do túnel, e você administra o servidor de dentro da rede ou pelo Tailscale. E `sudo bash scripts/ligar-atualizacoes.sh` instala sozinho as correções de segurança do sistema.
3. **Libere uma porta no roteador.** Em "encaminhamento de portas" (port forwarding), mande a porta externa **2222** (TCP) para a porta **22** do IP do servidor. Não libere nenhuma outra.
4. **Se o IP da internet muda**, o que é comum, crie um nome que o acompanhe (DDNS). Muitos roteadores têm a opção pronta.
5. **No programa do Windows**, use esse nome, ou o IP da internet, com a porta: `nome-da-empresa.exemplo.net:2222`.
6. **Teste de fora**, com o notebook na internet do celular.

Para administrar o servidor de fora, ponha antes a sua chave nele, de dentro da rede: só com chave se entra pela internet.

### Autorizar um computador

1. No Windows, abra o programa, escolha **Por SSH**, escreva o endereço do servidor e clique em **Entrar com o Google**.
2. Na primeira vez, o programa mostra um comando. Copie e rode no servidor, dentro de `~/conceito-cloud`. Se quem tem acesso ao servidor for outra pessoa, mande o comando a ela: ele não contém segredo.
3. Volte ao programa e clique em **Entrar com o Google** de novo.

```bash
sudo bash scripts/acesso-ssh.sh listar
sudo bash scripts/acesso-ssh.sh revogar LAPTOP-DA-ANA    # perdeu o computador: cai na hora
```

### Conferir o acesso

- [ ] Com o programa aberto, **Abrir na web** mostra a nuvem em `http://localhost:18080`, e o login com o Google funciona.
- [ ] De outro computador, `http://<IP do servidor>:18080` **não** abre.
- [ ] Reinicie o servidor: em menos de um minuto depois de ele voltar, o programa se reconecta sozinho.

| O que acontece | O que fazer |
|---|---|
| "chegou a outro servidor, e não a este" | O endereço no programa é de outra máquina. Se estiver certo, não autorize: alguém pode estar no meio do caminho |
| O programa pede a autorização de novo depois de autorizado | O SSH do servidor pode ter `AllowUsers`: inclua `conceito-nuvem`. Veja também `sudo journalctl -u ssh -n 30` |
| "o servidor não é o mesmo da primeira vez" | Se vocês reinstalaram o servidor ou trocaram de máquina, feche o programa, apague o arquivo `AppData\Local\ConceitoCloud\ssh\servidores` e conecte de novo. Se não, não siga |
| De fora conecta, mas dentro da empresa não | O roteador não deixa usar o endereço de fora estando dentro. Procure nele a opção **NAT loopback** (ou "hairpin") |
| "a nuvem não respondeu nele" | No servidor, `docker compose ps` e `curl -I http://127.0.0.1:18080` |

## 8. Acesso de emergência

Para entrar se o Google ou o Firebase estiverem fora do ar. Vem desligado.

```bash
bash scripts/senha-emergencia.sh
```

Cole no `.env` a linha que ele mostrar e rode `docker compose up -d`.

## Backup

É opcional. Para ligar, trocar de lugar ou desligar, rode no servidor e responda às perguntas:

```bash
cd ~/conceito-cloud
bash scripts/configurar-backup.sh
```

| Onde | Para quê |
|---|---|
| **Outro disco** no mesmo computador | Protege de um disco quebrado. Prepare o disco como no [passo 3](#3-discos) |
| **Outro servidor**, por SSH | Protege também de roubo ou incêndio, se ele ficar em outro lugar. O script mostra a linha para rodar nele |
| **Nenhum** | Se o disco quebrar, os arquivos se perdem. O app do celular, por padrão, também não apaga nada |

Trocar ou desligar não apaga as cópias que já existem. A situação aparece na nuvem, em **Configurações**.

Roda sozinho todo dia às 3h: banco, arquivos e `.env`, cifrados. Guarda 7 cópias diárias, 4 semanais e 12 mensais. Toda semana confere o disco e todo mês prova que a restauração funciona. Se o mini PC estava desligado na hora, faz ao ligar.

**Olhe uma vez por mês.** A nuvem não manda aviso se o backup falhar:

```bash
cd ~/conceito-cloud
docker compose ps backup                     # "unhealthy" = há problema
docker compose exec backup backup estado     # quando foi o último
docker compose logs --tail 30 backup         # o motivo
```

| O que aparece | O que fazer |
|---|---|
| "não consegui falar com o servidor do backup" | O outro servidor está desligado, mudou de endereço ou foi reinstalado. Se mudou, rode `bash scripts/configurar-backup.sh` de novo |
| "não achei o repositório" | O disco USB está desconectado. Conecte, rode `sudo mount -a` e depois `docker compose restart backup` |
| "o repositório tem defeito" | Troque o disco USB, formate como no passo 3 e rode `docker compose run --rm backup iniciar` |
| "não é a pasta da nuvem" | O disco de dados está desmontado. Rode `sudo mount -a` e depois `docker compose up -d --force-recreate` |

**O limite do backup em disco:** o disco USB fica ao lado do mini PC. Incêndio ou roubo leva os dois. Se puder, tenha um segundo disco, troque os dois de vez em quando e guarde um em outro lugar.

### Recuperar tudo num computador novo

1. Faça os passos 1, 2 e 3, **sem formatar o disco de backup**: só conecte e monte. A pasta dos arquivos precisa estar vazia.
2. No painel do Tailscale, em **Machines**, remova o servidor antigo, para o novo ficar com o mesmo nome. Gere outra chave (passo 4, item 3).
3. Baixe o projeto e rode `bash scripts/gerar-segredos.sh`. No `.env`, troque a `BACKUP_SENHA` pela que você anotou e preencha `COMPOSE_FILE`, `COMPOSE_PROFILES`, `DATA_DIR`, `BACKUP_DIR` e `TS_AUTHKEY`.
4. Os outros valores estão no `.env` antigo, que também vem no backup. Este comando o mostra:

   ```bash
   docker compose run --rm --no-deps backup mostrar-env
   ```

5. Restaure e suba:

   ```bash
   bash scripts/restaurar-backup.sh
   docker compose up -d --build
   ```

6. Desligue de novo a expiração da chave no painel (**Disable key expiry**).

Os programas de sincronização percebem a restauração sozinhos: devolvem à nuvem o que só existia nos computadores, e o que foi editado depois do backup vira cópia de conflito.

Para recuperar só um arquivo, não é preciso nada disto: use a **Lixeira** ou as **Versões** na própria nuvem.

## Atualizar

```bash
cd ~/conceito-cloud
docker compose exec backup backup agora
git pull
docker compose pull --ignore-buildable
docker compose up -d --build
docker image prune -f
```

O Linux se atualiza sozinho nas correções de segurança. Reinicie de vez em quando, com `sudo reboot`.

## Se algo não funcionar

| O que acontece | O que fazer |
|---|---|
| O endereço não abre em nenhum aparelho | `docker compose ps` e `docker compose logs --tail 50 tailscale` |
| O `tailscale` reinicia sem parar | A chave está vazia, errada ou vencida. Gere outra, ponha no `.env` e rode `docker compose up -d` |
| O servidor entrou na rede, mas o endereço dá erro de certificado ou não responde | Falta o **Enable HTTPS** do passo 4 |
| O login do Google abre e falha | Falta o endereço em **Authorized domains** (passo 5), ou os valores `VITE_FIREBASE_*` mudaram e falta `docker compose up -d --build` |
| O link temporário não abre de fora | `docker compose logs --tail 20 funil`. Se disser que não conseguiu ligar, falta o passo 4, item 4 |
| A `api` não sobe e fala em disco desmontado | `sudo mount -a` e depois `docker compose up -d --force-recreate api` |
| Nada abre, mas você está no próprio mini PC | `curl -I http://127.0.0.1:18080` mostra se a nuvem responde sem o Tailscale |
