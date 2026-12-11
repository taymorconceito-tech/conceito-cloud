# 0002. Armazenamento: arquivos com os nomes reais no disco

Status: aceita | Data: 2026-12-11

## Contexto

A nuvem guarda os arquivos da empresa num mini PC. O maior risco do projeto é perder arquivos (design doc). Precisamos de lixeira e histórico de versões, e o programa de sincronização e o WebDAV operam sobre os mesmos arquivos.

## Opções consideradas

1. **Arquivos com os nomes reais** (como OpenCloud e Nextcloud). A árvore de pastas é o próprio disco; o banco guarda identificadores e informações extras.
   - Prós: backup e recuperação sem o sistema.
   - Contras: versões são cópias inteiras; disco e banco precisam ficar em sincronia.
2. **Blocos endereçados por hash** (como Seafile). Toda a árvore fica no banco.
   - Prós: deduplicação e versões baratas.
   - Contras: arquivos ilegíveis sem o sistema; um bug no banco "perde" arquivos.

## Decisão

**Opção 1.** Estrutura em `DATA_DIR`:

```
DATA_DIR/
  arquivos/
    empresa/            espaço compartilhado entre os sócios
    pessoal/<usuario>/  pasta pessoal de cada um
  .versoes/<fileId>/<n>   versões anteriores (cópia inteira)
  .lixeira/<itemId>/      itens excluídos, com o caminho original no banco
  .tmp/                   envios em andamento (tus) e gravações temporárias
  banco/                  banco de dados (ver ADR de banco)
```

Regras:
- **Gravação atômica:** todo conteúdo novo é escrito em `.tmp/` no mesmo disco e só então movido com `rename` para o destino. Nunca escrevemos por cima de um arquivo em uso.
- **Sobrescrever** move a versão atual para `.versoes/` antes de colocar a nova. Limite configurável: padrão de 10 versões e 30 dias.
- **Excluir** move para `.lixeira/`. A limpeza automática acontece depois de 30 dias (configurável).
- O banco guarda, por arquivo: um id estável (que sobrevive a renomear e mover), o caminho, o tamanho, a data, a ETag/hash de conteúdo e as informações de compartilhamento e versões. O disco é a fonte da verdade do conteúdo; uma rotina de **reconciliação** detecta divergências entre os dois (arquivo mexido direto no disco) e corrige o banco.
- Nomes de arquivo são validados contra caminhos que escapam da pasta (`..`, separadores, nomes reservados do Windows como `CON` e `NUL`, caracteres inválidos no Windows) para que o programa de sincronização consiga recriá-los no PC.

## Consequências

Mais fácil:
- **Backup:** copiar `DATA_DIR` já é um backup legível.
- **Recuperação:** se o sistema quebrar, os arquivos continuam acessíveis direto no disco do mini PC.
- **Implementação:** WebDAV e download leem o arquivo direto do disco.

Mais difícil:
- **Espaço das versões:** cada versão é uma cópia inteira, controlada pelo limite configurável.
- **Renomear e mover:** precisam atualizar disco e banco juntos, com tratamento de falha no meio do caminho (a reconciliação cobre o resto).
- **Sem deduplicação.**
