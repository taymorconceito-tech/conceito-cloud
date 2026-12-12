# 0011. Acesso por túnel SSH, sem o Tailscale

Status: aceita | Data: 2026-12-12 | Complementa: [0009](0009-acesso-remoto-e-backup.md)

## Contexto

O usuário e o sócio querem usar a nuvem na empresa sem o Tailscale, tendo só acesso SSH ao servidor. O nginx já atende em `127.0.0.1:18080` no servidor, fechado para fora.

## Opções consideradas

1. **Cada um abre o túnel à mão** (`ssh -L`). Sem código, mas a sincronização para quando alguém esquece, e cada pessoa precisaria de uma conta com terminal no servidor.
2. **O programa do Windows mantém o túnel.** Escolhida.
3. Domínio próprio com HTTPS. Deixa o login exposto à internet; fica para quando houver mais gente ou celular.

## Decisão

- O programa roda o `ssh.exe` que vem com o Windows, sem dependência nova, e o mantém de pé. Se o programa morre, o Windows encerra o `ssh` junto (job object).
- A nuvem aparece no computador em `http://localhost:18080`. A porta é fixa porque a sessão do navegador e o Firebase dependem do endereço. `localhost` é tratado como seguro pelos navegadores, então o cookie `__Host-` continua valendo no Chrome, no Edge e no Firefox.
- Cada computador tem uma chave ed25519 própria, em `%LocalAppData%\ConceitoCloud\ssh`. No servidor, `scripts/acesso-ssh.sh` a autoriza para o usuário `conceito-nuvem`, que não tem senha nem terminal e só alcança `127.0.0.1:18080`. Isso é garantido duas vezes: na linha da chave (`restrict,permitopen`) e num bloco `Match User` do `sshd`. O SSH de quem administra não muda.
- **Primeira conexão:** o `ssh` aceita a identidade do servidor sem perguntar. Para alguém no meio não passar por ele, o comando de autorização leva a identidade vista pelo computador, e o script a recusa se não for a do servidor em que roda. Depois disso, uma identidade diferente é sempre recusada.
- Enquanto o túnel não está de pé, o programa não manda nada à porta 18080: quem a atende poderia ser outro programa.
- O login não muda: chegar à nuvem não é entrar nela.

## Consequências

Mais fácil:
- Nenhum serviço de terceiros no caminho, e nada além do SSH aberto no servidor.

Mais difícil:
- Só serve a computadores Windows com o programa aberto. Sem celular e sem links para quem é de fora.
- O SSH do servidor precisa ser alcançável de onde as pessoas estão. O instalador (`scripts/instalar-servidor.sh`) desliga o login por senha para quem vem da internet. Dentro da rede a senha continua valendo, para ninguém ficar trancado do lado de fora do próprio servidor.
- O cookie de `localhost` vale para todas as portas do computador: outro programa local que sirva páginas em `localhost` o receberia. Aceito, porque um programa assim já roda com as permissões da pessoa.
- Para a api, todos os acessos pelo túnel vêm do mesmo endereço. O bloqueio por tentativas no acesso de emergência passa a valer para todos juntos.

O Tailscale continua suportado, e os dois podem ser usados ao mesmo tempo.
