# Guia de uso da Conceito Cloud

Para quem usa a nuvem no dia a dia. Nos exemplos, troque:

- `nuvem.exemplo.ts.net` pelo endereço da sua nuvem;
- `voce@exemplo.com` pelo e-mail com que você entra.

**Antes de tudo:** o aparelho precisa do aplicativo do Tailscale, ligado e na conta de vocês. Sem ele, o endereço não abre.

**Se a sua nuvem é acessada por SSH,** não há Tailscale: instale o [programa do Windows](guia-de-sincronizacao.md) e use **Abrir na web** no painel dele. O endereço é `http://localhost:18080` e só abre com o programa aberto. O celular e os links para quem é de fora não funcionam nesse modo.

| Quero… | Use |
|---|---|
| Ver, enviar e baixar arquivos de vez em quando | [O navegador](#no-navegador) |
| Acessar pelo celular | [O aplicativo no celular](#no-celular) |
| Ter uma pasta no Windows que funciona sem internet | [O programa de sincronização](guia-de-sincronizacao.md) |
| Ter a nuvem como uma unidade no Windows | [O rclone](#unidade-no-windows-com-o-rclone-recomendado) |
| A mesma coisa, sem instalar nada | [A unidade de rede do Windows](#unidade-no-windows-sem-instalar-nada) |
| Mandar um arquivo para alguém de fora | [Um link temporário](#mandar-um-arquivo-para-alguém-de-fora) |

## No navegador

Abra `https://nuvem.exemplo.ts.net` e entre com o Google. Só entram os e-mails autorizados.

- **Empresa** é de todos. **Pessoal** só você vê.
- Arraste arquivos ou pastas para a página para enviar. Se a conexão cair, o envio continua de onde parou.
- O que você exclui vai para a **Lixeira** e fica lá por 30 dias.
- Ao substituir um arquivo, o anterior fica guardado: menu **⋮** do arquivo, **Versões**.
- **Mover do Pessoal para a Empresa** leva junto as versões anteriores, e os outros podem abri-las. Para levar só a versão atual, use **Copiar**. O que você já tinha excluído fica na sua lixeira.

## No celular

1. Com o Tailscale ligado, abra `https://nuvem.exemplo.ts.net` no Chrome (Android) ou no Safari (iPhone).
2. Instale:
   - **Android:** menu **⋮** do Chrome, **Adicionar à tela inicial** ou **Instalar app**.
   - **iPhone:** botão **Compartilhar**, **Adicionar à Tela de Início**.
3. Abra pelo ícone novo e entre com o Google.

Se o login falhar no aplicativo instalado, use a nuvem pelo navegador do celular.

## Criar uma senha de app

As unidades no computador não usam a conta Google. Elas usam uma senha própria, uma para cada aparelho:

1. No navegador, abra **Configurações**, **Senhas de app**.
2. Dê um nome ao aparelho (por exemplo, "Notebook da sala") e clique em **Criar senha**.
3. Copie a senha na hora: ela não aparece de novo.

Perdeu o aparelho? Clique em **Revogar** ao lado do nome dele. Os outros continuam funcionando.

## Unidade no Windows com o rclone (recomendado)

Aceita arquivos de qualquer tamanho e mantém a data original deles.

1. Instale o [WinFsp](https://winfsp.dev/rel/) e o [rclone](https://rclone.org/downloads/). Com o `winget`, no PowerShell:

   ```powershell
   winget install WinFsp.WinFsp
   winget install Rclone.Rclone
   ```

2. Feche o PowerShell e abra de novo, **sem** ser como administrador (senão a unidade não aparece para você).
3. Cadastre a nuvem. O comando pergunta a senha de app:

   ```powershell
   $senha = Read-Host "Senha de app"
   rclone config create conceito webdav url=https://nuvem.exemplo.ts.net/dav vendor=owncloud user=voce@exemplo.com pass=$senha --obscure
   ```

   O `vendor=owncloud` está certo: é o que faz o rclone guardar a data dos arquivos.

4. Confira. Devem aparecer `Empresa` e `Pessoal`:

   ```powershell
   rclone lsd conceito:
   ```

5. Monte a unidade `N:`. Ela existe enquanto essa janela estiver aberta:

   ```powershell
   rclone mount conceito: N: --vfs-cache-mode full --network-mode
   ```

**Para montar sozinha ao ligar o computador:** aperte `Win+R`, digite `shell:startup` e crie nessa pasta um atalho com este destino:

```
rclone mount conceito: N: --vfs-cache-mode full --network-mode --no-console
```

**Cuidado:** o arquivo só é enviado depois que você o fecha no programa. Espere alguns segundos antes de desligar o computador, ou mais se o arquivo for grande.

**Copiar uma pasta inteira**, sem montar a unidade:

```powershell
rclone copy "C:\Users\voce\Documentos\Projeto" "conceito:Empresa/Projeto" --progress
```

## Unidade no Windows sem instalar nada

Serve para uso leve. A Microsoft [descontinuou esse recurso](https://learn.microsoft.com/pt-br/windows/whats-new/deprecated-features): ele ainda existe, mas pode sair numa atualização futura e vem parado de fábrica.

1. Ligue o serviço e aumente o limite de tamanho, que é de só 50 MB por arquivo. No PowerShell **como administrador**:

   ```powershell
   Set-ItemProperty HKLM:\SYSTEM\CurrentControlSet\Services\WebClient\Parameters FileSizeLimitInBytes -Type DWord -Value 4294967295
   Set-Service WebClient -StartupType Automatic
   Restart-Service WebClient
   ```

   Com isso o limite passa a ser de cerca de 4 GB, o máximo. Para arquivos maiores, use o rclone ou o navegador.

2. No Explorador de Arquivos, clique com o botão direito em **Este Computador**, **Mapear unidade de rede**.
3. Em **Pasta**, digite `https://nuvem.exemplo.ts.net/dav`.
4. Marque **Conectar usando credenciais diferentes** e clique em **Concluir**.
5. Entre com o seu e-mail e a **senha de app** (não a do Google).

## Mandar um arquivo para alguém de fora

1. No navegador, abra o menu **⋮** do arquivo ou da pasta e clique em **Criar link**.
2. Escolha o prazo (1, 3 ou 7 dias) e, se quiser, uma senha.
3. Copie o link na hora: ele não aparece de novo.

A pessoa abre sem conta e sem Tailscale. Uma pasta é baixada como `.zip`.

- Um link novo pode levar até 1 minuto para abrir de fora.
- Mande a senha por outro meio, não junto do link.
- Para cancelar antes do prazo: **Configurações**, **Links ativos**, **Cancelar**.
- Excluir o arquivo, ou movê-lo para outro espaço, também cancela o link.

## Se algo não funcionar

| O que aparece | O que fazer |
|---|---|
| O endereço não abre, ou "Sem conexão com a nuvem" | Ligue o Tailscale neste aparelho |
| "Esta conta Google não tem acesso" | Entre com o e-mail autorizado, ou peça ao administrador para autorizar o seu |
| O Windows pede a senha toda hora, ou a recusa | Use a senha de app, não a do Google. Depois de 5 erros, espere 15 minutos |
| Erro `0x800700DF`, "o tamanho do arquivo excede o limite" | Faça o passo 1 de [Unidade no Windows sem instalar nada](#unidade-no-windows-sem-instalar-nada) |
| "O nome da rede não foi encontrado" ao mapear | O serviço WebClient está parado: é o mesmo passo 1 |
| `rclone` fala em `WinFsp` | Instale o WinFsp e abra o PowerShell de novo |
| O link dá erro para a pessoa de fora | Espere 1 minuto. Se continuar, veja em **Links ativos** se ele ainda vale |
