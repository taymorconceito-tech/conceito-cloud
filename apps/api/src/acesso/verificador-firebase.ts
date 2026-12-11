import { Inject, Injectable } from '@nestjs/common';
import { initializeApp, type App } from 'firebase-admin/app';
import { getAuth } from 'firebase-admin/auth';
import { ErroApp } from '../comum/erros.js';
import type { Ambiente } from '../config/ambiente.js';
import { AMBIENTE } from '../config/configuracao.module.js';

export interface IdentidadeGoogle {
  uid: string;
  email?: string;
  emailVerificado: boolean;
  provedor: string;
  /** Momento em que a pessoa fez login no Google (não o da renovação do token). */
  autenticadoEm: Date;
}

/** Abstração injetável: os testes trocam por uma versão falsa (ADR 0008). */
export abstract class VerificadorDeToken {
  abstract verificar(idToken: string): Promise<IdentidadeGoogle>;
}

@Injectable()
export class VerificadorFirebase extends VerificadorDeToken {
  private app?: App;

  constructor(@Inject(AMBIENTE) private readonly env: Ambiente) {
    super();
  }

  async verificar(idToken: string): Promise<IdentidadeGoogle> {
    const projectId = this.env.FIREBASE_PROJECT_ID;
    if (!projectId) {
      throw new ErroApp(503, 'google_nao_configurado', 'O login com Google não está configurado');
    }
    this.app ??= initializeApp({ projectId });
    let t;
    try {
      t = await getAuth(this.app).verifyIdToken(idToken);
    } catch (erro) {
      // Sem as chaves do Google não dá para julgar o token: é indisponibilidade, não recusa.
      if ((erro as { code?: string }).code === 'auth/internal-error') {
        throw new ErroApp(503, 'google_indisponivel', 'Não foi possível falar com o Google agora');
      }
      throw new ErroApp(401, 'token_invalido', 'Login do Google inválido ou vencido');
    }
    return {
      uid: t.uid,
      email: t.email,
      emailVerificado: t.email_verified === true,
      provedor: t.firebase.sign_in_provider,
      autenticadoEm: new Date(t.auth_time * 1000),
    };
  }
}
