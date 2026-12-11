import { initializeApp, type FirebaseApp } from 'firebase/app';
import {
  browserPopupRedirectResolver,
  browserSessionPersistence,
  getRedirectResult,
  GoogleAuthProvider,
  initializeAuth,
  signInWithPopup,
  signInWithRedirect,
  signOut,
  type Auth,
  type UserCredential,
} from 'firebase/auth';

const config = {
  apiKey: import.meta.env.VITE_FIREBASE_API_KEY as string | undefined,
  authDomain: import.meta.env.VITE_FIREBASE_AUTH_DOMAIN as string | undefined,
  projectId: import.meta.env.VITE_FIREBASE_PROJECT_ID as string | undefined,
  appId: import.meta.env.VITE_FIREBASE_APP_ID as string | undefined,
};

export const googleConfigurado = Boolean(config.apiKey && config.authDomain && config.projectId);

let app: FirebaseApp | undefined;
let auth: Auth | undefined;
function obterAuth(): Auth {
  app ??= initializeApp(config);
  auth ??= initializeAuth(app, {
    persistence: browserSessionPersistence,
    popupRedirectResolver: browserPopupRedirectResolver,
  });
  return auth;
}

/** O Firebase só prova quem é a pessoa. Quem mantém o acesso é a sessão da nossa API. */
async function tokenDe(c: UserCredential): Promise<string> {
  const token = await c.user.getIdToken();
  await signOut(obterAuth());
  return token;
}

/** Devolve o ID token, ou nulo se a página foi para o login por redirecionamento. */
export async function entrarComGoogle(): Promise<string | null> {
  const provedor = new GoogleAuthProvider();
  provedor.setCustomParameters({ prompt: 'select_account' });
  try {
    return await tokenDe(await signInWithPopup(obterAuth(), provedor));
  } catch (e) {
    const codigo = (e as { code?: string }).code;
    // Comum na PWA instalada no celular.
    if (
      codigo === 'auth/popup-blocked' ||
      codigo === 'auth/operation-not-supported-in-this-environment'
    ) {
      await signInWithRedirect(obterAuth(), provedor);
      return null;
    }
    if (codigo === 'auth/popup-closed-by-user' || codigo === 'auth/cancelled-popup-request') {
      throw new Error('O login foi cancelado');
    }
    throw new Error('Não foi possível entrar com o Google. Tente de novo');
  }
}

/** Termina um login que voltou por redirecionamento. */
export async function tokenDoRetorno(): Promise<string | null> {
  if (!googleConfigurado) return null;
  const c = await getRedirectResult(obterAuth()).catch(() => null);
  return c ? tokenDe(c) : null;
}
