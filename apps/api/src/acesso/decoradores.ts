import { createParamDecorator, SetMetadata, type ExecutionContext } from '@nestjs/common';
import type { Request } from 'express';
import type { Usuario } from '../banco/entidades.js';

/** `via` diz como a requisição se autenticou. */
export interface Autenticado {
  usuario: Usuario;
  via: 'sessao' | 'senha-app';
  sessaoId?: string;
}

export type RequisicaoAutenticada = Request & { acesso?: Autenticado };

export const PUBLICA = 'acesso:publica';
/** Rota que passa sem login. Toda rota sem este decorador exige credencial. */
export const Public = () => SetMetadata(PUBLICA, true);

export const SO_SESSAO = 'acesso:so-sessao';
/** Recusa senha de app: um dispositivo não pode criar nem gerenciar credenciais. */
export const SomenteSessao = () => SetMetadata(SO_SESSAO, true);

export const Acesso = createParamDecorator(
  (_: unknown, ctx: ExecutionContext) =>
    ctx.switchToHttp().getRequest<RequisicaoAutenticada>().acesso,
);
export const UsuarioAtual = createParamDecorator(
  (_: unknown, ctx: ExecutionContext) =>
    ctx.switchToHttp().getRequest<RequisicaoAutenticada>().acesso?.usuario,
);
