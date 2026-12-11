# Design doc: Conceito Cloud

Data: 2026-12-11 | Status: aprovado

## Problema

A Conceito guarda e compartilha os arquivos da empresa no Google Drive. O problema não é custo nem espaço: a empresa quer **um produto próprio**, com a marca dela, que possa evoluir do jeito que precisar, em vez de depender de uma ferramenta de terceiros.

## Usuários

- **Dono e sócio:** contas com login. Usam a nuvem todos os dias pelo navegador, por uma pasta no PC e pelo celular.
- **Clientes e pessoas de fora:** não têm conta. Recebem links de arquivos ou pastas.

Uso atual no Drive: navegador, pasta sincronizada no PC, celular e links para clientes. Não editam documentos no navegador: os arquivos são abertos no Word, no Excel etc. do computador.

## Reenquadramento

A Conceito quer **a sua própria nuvem de arquivos**: os arquivos ficam num mini PC da empresa, e os dois sócios acessam pelo navegador, pelo PC e pelo celular, de qualquer lugar, compartilhando links com clientes.

## Premissas

1. São 2 usuários no início, criados pelo administrador, sem cadastro aberto. Clientes só recebem links.
2. A nuvem guarda, organiza e compartilha arquivos; ninguém edita documentos no navegador. A visualização de PDF, imagem e vídeo no navegador é desejável.
3. Desenvolvimento e testes locais primeiro, com pouco espaço. Depois a nuvem vai para um **mini PC** da empresa, publicado na internet com HTTPS e **sem abrir portas no roteador** (túnel).
4. O maior risco é perder arquivos: o backup faz parte do produto desde a v1.

## Solução escolhida: A. Servidor próprio + web + WebDAV

Nextcloud e OpenCloud (opencloud-eu/opencloud) servem só de **referência**, para o modelo de compartilhamento, o uso de WebDAV e a interface. Nenhum código deles é usado.

**Escopo de entrega: v1 + v2 juntas** (decisão do usuário em 2026-12-11).

**v1 inclui:**
- **Servidor próprio** num mini PC (ou na máquina de desenvolvimento), empacotado para subir com um comando.
- **Login com a conta Google** (Google OAuth / OpenID Connect): só entram os e-mails autorizados pelo administrador (os dois sócios); qualquer outra conta Google é recusada. Há também um **acesso de emergência local** do administrador, com senha forte e desligável, para não perder o acesso se o Google ou o domínio cair.
- **Senhas de app para WebDAV e para o programa de sincronização**: unidade de rede e rclone não fazem login no Google, então cada sócio gera, na interface web, uma senha específica por dispositivo, que pode ser revogada.
- **Interface web própria** com a marca da Conceito: navegar em pastas, enviar (inclusive arquivos grandes e várias de uma vez, arrastando), baixar, criar pasta, renomear, mover, excluir, buscar pelo nome e pré-visualizar PDF e imagem.
- **Lixeira**: o que é excluído pode ser restaurado por um tempo.
- **Espaço compartilhado** entre os sócios, mais uma pasta pessoal de cada um.
- **Links públicos** de arquivo ou pasta, com senha opcional, data de expiração e opção de só baixar ou também enviar.
- **Celular**: a interface web funciona bem no celular e pode ser instalada como app (PWA), com envio de fotos.
- **Pasta no PC via WebDAV**: a nuvem aparece como unidade de rede no Windows ou no Mac, ou sincroniza com uma ferramenta pronta, como o rclone. Haverá um guia de configuração.
- **Backup** automático dos arquivos e do banco, com restauração testada.

**v2 inclui:**
- **Programa de sincronização próprio para PC** (Windows primeiro), equivalente ao "Drive para computador": mantém uma pasta local em sincronia com a nuvem nos dois sentidos, roda em segundo plano e mostra o status. Usa a mesma API e o WebDAV do servidor e se autentica com uma senha de app.
  - Regras de segurança da sincronização: nunca apagar sem antes mandar para a lixeira; detectar conflitos e guardar as duas cópias (`arquivo (conflito de Fulano 2026-12-11).docx`); pausar e pedir confirmação quando uma exclusão em massa for detectada.
- **Histórico de versões**: cada vez que um arquivo é sobrescrito, a versão anterior é guardada e pode ser restaurada pela web, com limite configurável de versões e dias.

## Fora do escopo

- App nativo de celular para Android ou iOS (o celular usa a PWA).
- Programa de sincronização para Mac e Linux (depois do Windows).
- Edição de documentos no navegador (OnlyOffice/Collabora).
- Contas para clientes, grupos e permissões finas por pasta além de "compartilhado" e "pessoal".
- Login por outros provedores além do Google.
- Criptografia ponta a ponta.
- Migração automática do Google Drive (a v1 tem um guia manual: baixar pelo Google Takeout e enviar).

## Critérios de sucesso

1. Os dois sócios usam a Conceito Cloud **em vez do Drive** por 30 dias seguidos, sem voltar a ele para o dia a dia.
2. Funciona de fora da rede da empresa (4G, outra cidade) pelo navegador, pelo celular e pela unidade WebDAV no PC.
3. Envio de um arquivo de 2 GB pelo navegador sem erro, retomando se a conexão cair.
4. Um link enviado a um cliente abre sem login e deixa de funcionar quando expira ou é revogado.
5. A restauração do backup é testada: apagar tudo num ambiente de teste e recuperar arquivos e contas.
6. Nenhum arquivo perdido no período.
7. Login com a conta Google dos sócios funciona; uma conta Google fora da lista é recusada.
8. O programa de sincronização mantém uma pasta de teste com milhares de arquivos em sincronia nos dois PCs, inclusive com edições simultâneas (gera cópia de conflito, sem perder nenhuma versão).
9. Uma versão antiga de um arquivo sobrescrito é restaurada pela web.

## Riscos

| Risco | Impacto | Mitigação |
|---|---|---|
| Perda de arquivos (bug, disco do mini PC, exclusão sem querer) | Muito alto | Lixeira, backup automático para outro disco ou local, teste de restauração, operações de arquivo atômicas |
| Exposição na internet (invasão, senha fraca, link vazado) | Alto | HTTPS sempre, túnel sem porta aberta, limite de tentativas de login, links com expiração e revogação, auditoria de segurança na Fase 2 |
| Mini PC desligado ou sem internet | Médio | Nobreak simples, reinício automático do serviço, aviso no README; quem quiser alta disponibilidade migra para VPS |
| WebDAV no Windows é limitado (o Explorador do Windows impõe limites de tamanho de arquivo e de HTTPS) | Médio | Guia com a configuração do Windows e alternativa via rclone; testar com a unidade de rede nativa |
| Programa de sincronização apaga ou sobrescreve arquivos por engano (conflitos, relógio, exclusão em massa) | Muito alto | Exclusões vão para a lixeira, cópias de conflito, histórico de versões, pausa em exclusão em massa, bateria de testes de cenários de sincronização antes de usar com dados reais |
| Login depende do Google (conta suspensa, Google fora, configuração do OAuth) | Médio | Lista de e-mails autorizados, acesso de emergência local, senhas de app independentes do Google para WebDAV e sincronização |
| Escopo v1 + v2 juntas aumenta o tempo até a primeira entrega | Médio | Implementar em ordem: servidor e web primeiro (usáveis sozinhos), sincronização por último |
| Manter um produto próprio dá trabalho contínuo (atualizações, segurança) | Médio | Poucas dependências, bem mantidas; atualização documentada |
