# Pasta sincronizada no Windows

O programa `conceito-sync` mantém uma pasta do seu computador igual à nuvem, nos dois sentidos. Os arquivos ficam no seu disco: abrem sem internet e, quando a conexão volta, as mudanças sobem sozinhas.

Se você só quer ver os arquivos da nuvem sem ocupar o disco, use [a unidade com o rclone](guia-de-uso.md#unidade-no-windows-com-o-rclone-recomendado). Não use as duas coisas na mesma pasta.

## Instalar

Precisa de Windows 10 ou 11 de 64 bits e do Tailscale ligado.

1. Na nuvem, pelo navegador, [crie uma senha de app](guia-de-uso.md#criar-uma-senha-de-app) para este computador e copie-a.
2. Dê dois cliques no `ConceitoCloud-Instalador.exe`. O Windows pode avisar que "protegeu o computador", porque o programa não tem assinatura paga: confira que o arquivo é o que você recebeu de quem cuida da nuvem, clique em **Mais informações** e em **Executar assim mesmo**.
3. Confirme a instalação. Ela vale só para a sua conta do Windows e não pede senha de administrador.
4. Responda às perguntas na janela que se abre:
   - **Endereço da nuvem:** por exemplo, `nuvem.exemplo.ts.net`
   - **E-mail:** o mesmo da nuvem
   - **Senha de app:** cole a senha (ela não aparece) e tecle Enter
   - **Pasta neste computador:** Enter aceita a sugestão, `C:\Users\<você>\Conceito Cloud`
5. A janela se fecha e aparece um ícone ao lado do relógio. Se não o vir, clique na setinha **^**.

Se errar a senha ou fechar a janela antes do fim, abra **Conceito Cloud** no menu Iniciar e responda de novo.

O programa passa a abrir junto com o Windows. Para mudar isso, desmarque **Iniciar com o Windows** no menu do ícone. Depois de instalar, pode apagar o arquivo do instalador.

Escolha uma pasta que **não** esteja dentro do OneDrive, do Google Drive ou do Dropbox: dois programas mexendo nos mesmos arquivos geram cópias e confusão.

## No dia a dia

Dentro da pasta há uma para cada espaço: **Empresa**, que é de todos, e **Pessoal**, só sua. Trabalhe nelas normalmente. O que fica fora dessas duas não é enviado.

| O ícone diz | Significa |
|---|---|
| Tudo sincronizado | Os dois lados estão iguais |
| Enviando e baixando | Espere antes de desligar, se tiver pressa de ver o arquivo em outro lugar |
| Sem conexão | Continue trabalhando; tudo sobe quando a conexão voltar |
| Pausado | Você pausou. Clique em **Retomar**. Se o computador reiniciar, retoma sozinho |
| Exclusões esperam sua confirmação | Veja [Muitas exclusões de uma vez](#muitas-exclusões-de-uma-vez) |
| Itens ficaram de fora | Abra o menu para ver quais e por quê |

### Quando duas pessoas mudam o mesmo arquivo

Nada se perde. O arquivo com o nome original fica com a versão que chegou primeiro à nuvem. A outra vira uma cópia ao lado, por exemplo `Proposta (conflito de Ana 2026-12-12 1030).docx`. Compare as duas, junte o que precisar e exclua a que sobrar.

Se um excluiu e o outro editou, o arquivo editado fica.

### O que acontece ao excluir

- Você exclui no computador: some da nuvem e dos outros computadores. Fica 30 dias na **Lixeira** da nuvem.
- Alguém exclui na nuvem: o arquivo sai da sua pasta e fica 30 dias em `.conceito-sync-excluidos`, dentro da pasta sincronizada. Não vai para a Lixeira do Windows, porque ela pode apagar arquivos grandes de vez sem avisar.

### Muitas exclusões de uma vez

Se mais de 50 arquivos, ou mais de 20% deles, forem excluídos de uma vez (a partir de 5 arquivos), **tudo para** até você decidir no ícone:

- **Trazer de volta:** foi engano. Os arquivos são restaurados.
- **Excluir nos dois lados:** foi de propósito.

### Quando o servidor é restaurado de um backup

Os computadores percebem e comparam tudo de novo. O que só existia neles volta para a nuvem. Um arquivo editado depois do backup aparece duas vezes: a versão do backup, com o nome original, e a sua, como cópia de conflito. O que tinha sido excluído depois do backup pode reaparecer.

### O que não é sincronizado

- Mudanças feitas por programas que devolvem ao arquivo o tamanho e a data de antes, como os cofres do VeraCrypt, não são enviadas. A nuvem também não passa por cima delas.
- Arquivos temporários: os que começam com `~$` (Office aberto) ou terminam em `.tmp`, `desktop.ini` e `Thumbs.db`.
- Atalhos de sistema (links e junções) e arquivos que estão só na internet em outro serviço.
- Nomes que o Windows não aceita, como `con.txt` ou terminados em ponto.

Um arquivo aberto em outro programa espera ser fechado.

## Trocar de conta, de pasta ou de computador

Abra o PowerShell e vá para a pasta do programa com `cd $env:LocalAppData\ConceitoCloud`. Depois:

| Para | Comando |
|---|---|
| Trocar a senha de app, a pasta ou o endereço | `.\conceito-sync.exe entrar` |
| Conferir a conta e a conexão | `.\conceito-sync.exe status` |
| Desligar este computador da nuvem (os arquivos ficam) | `.\conceito-sync.exe sair` |

Antes, feche o programa: ícone, **Sair**. Depois, abra-o de novo.

Ao trocar de pasta, mova a antiga inteira para o lugar novo antes de rodar `entrar`. Assim nada precisa ser baixado de novo.

**Atualizar o programa:** dê dois cliques no instalador novo. Ele fecha o programa, troca e abre de novo; a conta e os arquivos continuam como estão.

**Desinstalar:** em **Configurações** do Windows, **Aplicativos**, **Aplicativos instalados**, procure **Conceito Cloud** e escolha **Desinstalar**. Os arquivos da pasta sincronizada ficam no computador. No navegador, revogue a senha de app.

**Perdeu o computador?** Revogue a senha de app dele no navegador, em **Configurações**. Ele deixa de sincronizar, mas os arquivos que já estavam no disco continuam lá: por isso, ative a criptografia do Windows (BitLocker).

## Se algo não funcionar

| O que aparece | O que fazer |
|---|---|
| O programa está aberto e não fechou | No ícone, escolha **Sair** e abra o instalador de novo |
| Sem conexão | Veja se o Tailscale está ligado e na conta certa |
| A nuvem recusou a senha de app | Crie outra no navegador e rode `entrar` |
| A pasta sincronizada não está no lugar | Ela foi movida, renomeada ou está num disco desconectado. Ponha-a de volta; nada é excluído enquanto isso |
| Falta a pasta de um dos espaços | Alguém apagou ou renomeou `Empresa` ou `Pessoal`. Desfaça; se não der, crie a pasta vazia com o mesmo nome e escolha **Trazer de volta** |
| Esta pasta já foi ligada a outra conta | Rode `entrar` e escolha outra pasta |
| O programa já está aberto | Procure o ícone na setinha **^** |
| Outro problema | Mande a quem cuida da nuvem o arquivo `AppData\Local\ConceitoCloud\sincronizacao.log`. Ele traz nomes de arquivos, mas não o conteúdo nem a senha |

## Para quem cuida da nuvem: gerar o programa

Num computador com Go 1.27, ou no Codespace do projeto:

```bash
scripts/gerar-sync.sh
```

O resultado é `sync/dist/ConceitoCloud-Instalador.exe`, com a soma SHA-256 ao lado para conferência. A versão, com a data e o commit, aparece no menu do ícone. O programa não se atualiza sozinho.
