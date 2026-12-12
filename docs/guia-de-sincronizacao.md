# Pasta sincronizada no Windows

O programa `conceito-sync` mantém uma pasta do seu computador igual à nuvem, nos dois sentidos. Os arquivos ficam no seu disco: abrem sem internet e, quando a conexão volta, as mudanças sobem sozinhas.

Se você só quer ver os arquivos da nuvem sem ocupar o disco, use [a unidade com o rclone](guia-de-uso.md#unidade-no-windows-com-o-rclone-recomendado). Não use as duas coisas na mesma pasta.

## Instalar

Precisa de Windows 10 ou 11 de 64 bits e, conforme a sua nuvem, do Tailscale ligado ou do endereço SSH do servidor. Quem cuida da nuvem sabe qual.

1. Dê dois cliques no `ConceitoCloud-Instalador.exe`. O Windows pode avisar que "protegeu o computador", porque o programa não tem assinatura paga: confira que o arquivo é o que você recebeu de quem cuida da nuvem, clique em **Mais informações** e em **Executar assim mesmo**.
2. Clique em **Instalar**. Vale só para a sua conta do Windows e não pede senha de administrador.
3. Na janela seguinte, preencha:
   - **Por SSH:** o endereço do servidor, por exemplo, `203.0.113.10`
   - ou **Por um endereço https:** por exemplo, `nuvem.exemplo.ts.net`
   - **Pasta neste computador:** pode deixar a sugestão, `C:\Users\<você>\Conceito Cloud`
4. Clique em **Entrar com o Google**. O navegador abre a nuvem: entre, confira se a conta é a certa e clique em **Conectar**. Para entrar com outra, clique em **Entrar com outra conta Google**.
   Por SSH, na primeira vez o programa mostra antes um comando. Mande-o a quem cuida do servidor e, depois que a pessoa rodar, clique em **Entrar com o Google** de novo.
5. Volte à janela do programa. Ela passa a mostrar o andamento, e aparece um ícone ao lado do relógio. Se não o vir, clique na setinha **^**.

Se o Google estiver fora do ar, o administrador pode usar **Acesso de emergência** na tela de login do navegador.

Pode fechar a janela: a sincronização continua. Para vê-la de novo, abra **Conceito Cloud** no menu Iniciar ou escolha **Abrir o painel** no ícone.

O programa passa a abrir junto com o Windows. Para mudar isso, desmarque **Iniciar com o Windows** no painel. Depois de instalar, pode apagar o arquivo do instalador.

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

No painel, clique em **Trocar conta ou pasta** e depois em **Entrar com o Google**. No navegador, **Entrar com outra conta Google** deixa escolher. Serve também para trocar o endereço.

Cada conta tem a sua pasta. Se a sugerida já for de outra, o programa usa `Conceito Cloud - <e-mail>`; os arquivos da conta anterior ficam onde estavam.

Ao trocar de pasta, mova a antiga inteira para o lugar novo antes de fazer a troca. Assim nada precisa ser baixado de novo.

**Atualizar o programa:** dê dois cliques no instalador novo. Ele fecha o programa, troca e abre de novo; a conta e os arquivos continuam como estão.

**Desinstalar:** em **Configurações** do Windows, **Aplicativos**, **Aplicativos instalados**, procure **Conceito Cloud** e escolha **Desinstalar**. Os arquivos da pasta sincronizada ficam no computador. No navegador, revogue a senha de app.

**Perdeu o computador?** Revogue a senha de app dele no navegador, em **Configurações**. Ele deixa de sincronizar, mas os arquivos que já estavam no disco continuam lá: por isso, ative a criptografia do Windows (BitLocker).

## Se algo não funcionar

| O que aparece | O que fazer |
|---|---|
| O programa está aberto e não fechou | No ícone, escolha **Sair** e abra o instalador de novo |
| Sem conexão com a nuvem | Leia a linha de baixo, que diz o motivo. Se vocês usam o Tailscale, veja se ele está ligado e na conta certa |
| O servidor ainda não autorizou este computador | A autorização foi cancelada. Use **Trocar conta ou pasta**: o programa mostra o comando para autorizar de novo |
| O servidor não é o mesmo da primeira vez | Avise quem cuida da nuvem antes de continuar |
| Outro programa está usando a porta 18080 | Feche o outro programa, ou reinicie o computador |
| O acesso deste computador foi cancelado | A senha de app dele foi revogada, ou a conta foi desativada. Use **Trocar conta ou pasta** e entre de novo |
| A pasta sincronizada não está no lugar | Ela foi movida, renomeada ou está num disco desconectado. Ponha-a de volta; nada é excluído enquanto isso |
| Falta a pasta de um dos espaços | Alguém apagou ou renomeou `Empresa` ou `Pessoal`. Desfaça; se não der, crie a pasta vazia com o mesmo nome e escolha **Trazer de volta** |
| Esta pasta já foi ligada a outra conta | Use **Trocar conta ou pasta** e escolha outra |
| O programa já está aberto | Procure o ícone na setinha **^** |
| Outro problema | Mande a quem cuida da nuvem o arquivo `AppData\Local\ConceitoCloud\sincronizacao.log`. Ele traz nomes de arquivos, mas não o conteúdo nem a senha |

## Para quem cuida da nuvem: gerar o programa

Num computador com Go 1.27, ou no Codespace do projeto:

```bash
scripts/gerar-sync.sh
```

O resultado é `sync/dist/ConceitoCloud-Instalador.exe`, com a soma SHA-256 ao lado para conferência. A versão, com a data e o commit, aparece no menu do ícone. O programa não se atualiza sozinho.
