# 0006. Programa de sincronização: detecção de mudanças e conflitos

Status: aceita | Data: 2026-12-11

## Contexto

O programa de sincronização para Windows (Go, ADR 0001) mantém uma pasta local em sincronia nos dois sentidos com a nuvem. É a parte de maior risco de perda de arquivos (design doc).

## Opções consideradas

1. **Varredura periódica completa** dos dois lados.
   - Prós: simples.
   - Contras: lenta com milhares de arquivos; não distingue "apagado" de "nunca existiu".
2. **Registro de mudanças no servidor + observação da pasta no PC + estado local conhecido.** É o modelo usado por clientes maduros de sincronização.

## Decisão

**Opção 2.**

**Peças:**
- **Servidor:** `GET /api/v1/changes?since=<seq>` (ADR 0005), consultado a cada 30 s e logo após cada envio local.
- **PC:** observação da pasta com `fsnotify`, mais uma varredura completa de segurança ao iniciar e a cada 1 h. Debounce de 2 s para arquivos que ainda estão sendo gravados.
- **Estado local:** SQLite (`modernc.org/sqlite`, sem CGO) com, por item, id do servidor, caminho, ETag e, do lado local, tamanho, data e hash do último estado sincronizado. É a base de três pontas: "como estava", "como está aqui" e "como está lá".

**Regras de decisão por item**, comparando com o último estado sincronizado:

| Local | Servidor | Ação |
|---|---|---|
| mudou | igual | envia (tus) |
| igual | mudou | baixa (para `.tmp` local e troca atômica) |
| mudou | mudou (conteúdo diferente) | **conflito**: mantém a do servidor no nome original e salva a local como `Nome (conflito de <usuário> AAAA-MM-DD HHMM).ext`, e envia essa cópia também |
| apagou | igual | apaga no servidor (vai para a lixeira do servidor) |
| igual | apagou | move o arquivo local para `.conceito-sync-excluidos`, por 30 dias (revisto em 2026-12-12: a lixeira do Windows pode apagar de vez e responder que deu certo) |
| apagou | mudou | restaura do servidor (a edição vence a exclusão) |
| mudou | apagou | reenvia (a edição vence a exclusão) |

**Proteções:**
- **Exclusão em massa:** mais de 50 exclusões, ou mais de 20% dos arquivos (a partir de 5), num ciclo **pausa** a sincronização e pede confirmação no ícone da bandeja.
- **Renomear e mover** são detectados (mesmo hash e tamanho) e aplicados como movimento, não como apagar e criar.
- **Arquivos ignorados:** temporários do Office (`~$*`), `desktop.ini`, `Thumbs.db`, `*.tmp`. Arquivos abertos e bloqueados são tentados de novo depois.
- **Nomes inválidos no Windows** vindos do servidor são recusados com aviso, nunca renomeados em silêncio.
- **Nunca sobrescrever sem versão:** todo envio que substitui um arquivo gera uma versão no servidor (ADR 0002).
- **Sem conexão** (Tailscale desligado, sem internet): o programa acumula as mudanças locais e sincroniza quando voltar, sem tratar a falta de resposta como exclusão.

**Interface:**
- Ícone na bandeja (`fyne.io/systray`) com status (sincronizado, sincronizando, pausado, sem conexão, erro), pausar e retomar, abrir a pasta e abrir a web.
- Login pela senha de app (ADR 0003), guardada no Gerenciador de Credenciais do Windows. Em vez de digitá-la, a pessoa pode clicar em **Entrar com o Google**: o programa abre a nuvem no navegador, a pessoa confirma a conta, e a página devolve a `127.0.0.1` um código de uso único, válido por 2 minutos, que só o programa que começou o pedido troca por uma senha de app (PKCE). A senha nunca passa pelo navegador.

**Instalação (2026-12-12):** o instalador é o próprio programa. Aberto fora de `%LocalAppData%\ConceitoCloud`, ele se copia para lá, cria o atalho no menu Iniciar e a entrada em "Aplicativos instalados", sem administrador. Evita uma ferramenta a mais (NSIS, Inno Setup) para gerar um arquivo só.

**Janela (2026-12-12):** as telas de instalar, conectar, acompanhar e remover são uma página embutida no programa, servida só em `127.0.0.1` com senha sorteada a cada abertura, e mostrada pelo Edge em modo de aplicativo. Não acrescenta dependência e pode ser testada fora do Windows.

## Consequências

Mais fácil:
- Sincronização incremental e rápida.
- Conflitos e exclusões nunca destroem conteúdo.

Mais difícil:
- **Lógica de três pontas** exige uma **bateria de cenários automatizada** (dois clientes simulados contra um servidor de teste) antes de usar com dados reais.
- Edições simultâneas geram cópias de conflito que alguém precisa resolver à mão.

## Fontes (acessadas em 2026-12-11)

- fsnotify v1.10.1: https://pkg.go.dev/github.com/fsnotify/fsnotify
