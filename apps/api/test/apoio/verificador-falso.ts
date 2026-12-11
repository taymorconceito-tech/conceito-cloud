import {
  VerificadorDeToken,
  type IdentidadeGoogle,
} from '../../src/acesso/verificador-firebase.js';
import { ErroApp } from '../../src/comum/erros.js';

/** Faz o papel do Google: cada token de teste aponta para uma identidade. */
export class VerificadorFalso extends VerificadorDeToken {
  private readonly tokens = new Map<string, IdentidadeGoogle>();

  emitir(email: string, extra: Partial<IdentidadeGoogle> = {}): string {
    const token = `token-${this.tokens.size}`;
    this.tokens.set(token, {
      uid: `uid-${email}`,
      email,
      emailVerificado: true,
      provedor: 'google.com',
      autenticadoEm: new Date(),
      ...extra,
    });
    return token;
  }

  async verificar(idToken: string): Promise<IdentidadeGoogle> {
    const id = this.tokens.get(idToken);
    if (!id) throw new ErroApp(401, 'token_invalido', 'Login do Google inválido ou vencido');
    return id;
  }
}
