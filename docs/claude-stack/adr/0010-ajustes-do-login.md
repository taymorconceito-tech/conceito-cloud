# 0010. Ajustes do login na implementação

Status: aceita | Data: 2026-12-11 | Ajusta: [0003](0003-login.md), [0007](0007-configuracao-segredos.md)

## Contexto

O ADR 0003 pede duas coisas que não funcionam juntas: verificar o ID token "com checagem de revogação" e inicializar o `firebase-admin` só com o ID do projeto. A checagem de revogação consulta o serviço do Firebase e exige a chave da conta de serviço.

## Decisão

1. **Sem checagem de revogação e sem chave de serviço.** No lugar dela, o servidor só aceita um ID token cujo login no Google tenha **no máximo 10 minutos** (`auth_time`). O token é usado uma vez, para abrir a nossa sessão, que pode ser encerrada pelo servidor.
2. **O provedor do token precisa ser `google.com`.** Se alguém ativar outro tipo de login no console do Firebase, ele não vale aqui.
3. **Depois do primeiro login, o e-mail fica preso àquela conta Google** (UID). Para soltar (por exemplo, se o projeto do Firebase for recriado): `scripts/criar-usuario.sh --desvincular <email>`.
4. **Toda requisição que muda dados exige `X-Conceito-CSRF: 1`**, inclusive a do programa de sincronização. A exceção é o WebDAV, cujos clientes não mandam cabeçalhos próprios.
5. **Configuração sem `@nestjs/config`.** O compose já entrega as variáveis, então basta validar `process.env` com zod num provedor próprio. O comportamento do ADR 0007 é o mesmo, com uma dependência a menos.

## Consequências

- Nenhum segredo do Google fica no mini PC.
- Suspender a conta Google de alguém não encerra a sessão aberta aqui. Para isso, desative o usuário ou encerre a sessão.
