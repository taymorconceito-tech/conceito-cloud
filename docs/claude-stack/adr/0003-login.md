# 0003. Login: Firebase Authentication com Google, no modelo do scalex

Status: aceita | Data: 2026-12-11

## Contexto

O design doc pede login com a conta Google, restrito aos e-mails autorizados (os dois sócios). Também pede um acesso de emergência local e senhas de app para clientes que não fazem login no Google (WebDAV, rclone, programa de sincronização). O usuário definiu que o login deve seguir o modelo do projeto **scalex** (github.com/lucasjavit/scalex, lido em 2026-12-11, commit 6fd1bab).

Como o scalex faz:
- **Front-end (React):** Firebase Authentication (`firebase` ^12) com `GoogleAuthProvider`, configuração por variáveis `VITE_FIREBASE_*`, e um `AuthContext` com `onAuthStateChanged`.
- **Back-end (NestJS):** o front-end envia o ID token do Firebase em `Authorization: Bearer`. O `FirebaseAuthGuard` (global) verifica o token com `firebase-admin` (^13) e busca o usuário no banco pelo UID do Firebase ou pelo e-mail. Rotas com o decorator `@Public()` passam sem login. O `request.user` recebe id, e-mail e papel (`role`).
- **Se o usuário não existe, o scalex o cria automaticamente.**

## Opções consideradas

1. **Copiar o scalex como está.** Rejeitada:
   - qualquer conta Google viraria usuário da nuvem da empresa;
   - links de download, miniaturas, PDF e vídeo não enviam o cabeçalho `Authorization`.
2. **Google OIDC direto no servidor** (`openid-client`), sem Firebase. Rejeitada: o usuário pediu o modelo do scalex. Ela continua viável no futuro.
3. **Modelo do scalex adaptado.** Escolhida.

## Decisão

**Firebase Authentication com Google, no modelo do scalex, com estas adaptações:**

1. **Front-end:**
   - SDK `firebase/auth` com `GoogleAuthProvider` e `AuthContext` com `onAuthStateChanged`, como no scalex.
   - Configuração por `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`, `VITE_FIREBASE_PROJECT_ID` e `VITE_FIREBASE_APP_ID`. A configuração web do Firebase é pública por natureza; mesmo assim ela fica no `.env`, sem valores no código.
   - `signInWithPopup` no navegador e `signInWithRedirect` quando a PWA estiver instalada no celular, onde popups costumam falhar.
2. **Lista de autorizados, sem criação automática.** O guard nunca cria usuários. Só entra quem existe na tabela de usuários com o e-mail autorizado (cadastrado pelo administrador) e com `email_verified = true` no token. Os demais recebem 403 "acesso não autorizado". O UID do Firebase é vinculado ao usuário no primeiro login, como o "pending-first-login" do scalex.
3. **Troca por sessão própria.**
   - `POST /api/auth/session` recebe o ID token, verifica com `firebase-admin` (`verifyIdToken` com checagem de revogação), aplica a lista e cria uma sessão no banco.
   - O servidor devolve um cookie `httpOnly`, `Secure` e `SameSite=Lax`, com validade configurável (padrão de 7 dias, renovada com o uso). As demais rotas autenticam pelo cookie.
   - `POST /api/auth/logout` encerra a sessão.
   - Requisições que mudam dados exigem um cabeçalho anti-CSRF.
4. **Guard global no padrão do scalex:** um `AuthGuard` global com `@Public()` para as exceções (links públicos, health check, a própria troca de sessão). O `request.user` traz id, e-mail, nome e papel (`admin` ou `membro`).
5. **Servidor só com o ID do projeto.** O `firebase-admin` é inicializado com `FIREBASE_PROJECT_ID`, o que basta para verificar ID tokens. Não usamos a chave privada da conta de serviço. Se uma funcionalidade futura precisar dela, isso vira um ADR novo.
6. **Outros acessos, fora do Firebase:**
   - **Acesso de emergência:** login local do administrador com senha (hash argon2id), limite de tentativas e opção de desligar por configuração.
   - **Senhas de app:** uma por dispositivo, geradas pela web, guardadas como hash, revogáveis. Servem para WebDAV (Basic Auth sobre HTTPS) e para o programa de sincronização.

## Consequências

Mais fácil:
- O login fica igual ao que a equipe já conhece do scalex.
- O Firebase cuida da tela do Google, de contas com verificação em duas etapas e da renovação do token no navegador.
- Download, miniaturas e streaming funcionam com o cookie.
- A sessão própria pode ser cancelada pelo servidor sem depender do Google.

Mais difícil:
- Depende de um projeto Firebase (plano gratuito Spark cobre login com Google) e do domínio da nuvem cadastrado em "domínios autorizados" no Firebase. Para desenvolvimento, `localhost`.
- O login pelo navegador depende do Google e do Firebase estarem no ar. O acesso de emergência e as senhas de app cobrem essa falha.
- Há dois mecanismos de credencial para testar: sessão via Firebase e senha de app/emergência.

## Pendência para o usuário

Criar o projeto no Firebase Console, ativar o provedor Google em Authentication e registrar um app web para obter a configuração. O roteiro passo a passo vai no plano.

## Fontes

- scalex (referência pedida pelo usuário): https://github.com/lucasjavit/scalex. Arquivos lidos: `back-end/src/common/guards/firebase-auth.guard.ts`, `back-end/src/common/firebase/firebase-admin.service.ts`, `front-end/src/modules/auth-social/context/AuthContext.jsx`, `front-end/src/firebase.js`.
