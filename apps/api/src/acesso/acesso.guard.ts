import { Injectable, type CanActivate, type ExecutionContext } from '@nestjs/common';
import { Reflector } from '@nestjs/core';
import type { Request, Response } from 'express';
import { ErroApp } from '../comum/erros.js';
import { PUBLICA, SO_SESSAO, type Autenticado, type RequisicaoAutenticada } from './decoradores.js';
import { SenhasAppService } from './senhas-app.service.js';
import { COOKIE_SESSAO, SessoesService } from './sessoes.service.js';

const SO_LEITURA = new Set(['GET', 'HEAD', 'OPTIONS']);

/**
 * Páginas de outros sites não conseguem mandar este cabeçalho sem autorização (CORS), então
 * a presença dele prova que o pedido partiu da nossa interface ou do nosso programa.
 */
export function exigirCsrf(req: Request): void {
  if (!SO_LEITURA.has(req.method) && req.headers['x-conceito-csrf'] !== '1') {
    throw new ErroApp(403, 'csrf', 'Falta o cabeçalho X-Conceito-CSRF');
  }
}

@Injectable()
export class AcessoGuard implements CanActivate {
  constructor(
    private readonly refletor: Reflector,
    private readonly sessoes: SessoesService,
    private readonly senhasApp: SenhasAppService,
  ) {}

  async canActivate(ctx: ExecutionContext): Promise<boolean> {
    const alvos = [ctx.getHandler(), ctx.getClass()];
    if (this.refletor.getAllAndOverride<boolean>(PUBLICA, alvos)) return true;

    const req = ctx.switchToHttp().getRequest<RequisicaoAutenticada>();
    const acesso = await this.autenticar(req, ctx.switchToHttp().getResponse<Response>());
    if (!acesso) throw new ErroApp(401, 'nao_autenticado', 'Entre para continuar');
    exigirCsrf(req);
    if (acesso.via !== 'sessao' && this.refletor.getAllAndOverride<boolean>(SO_SESSAO, alvos)) {
      throw new ErroApp(403, 'somente_sessao', 'Faça isto pela interface web');
    }
    req.acesso = acesso;
    return true;
  }

  /** Também usada pelo WebDAV e pelo envio tus, que não passam pelo roteador do Nest. */
  async autenticar(req: Request, res: Response): Promise<Autenticado | null> {
    const basic = lerBasic(req.headers.authorization);
    if (basic) {
      const usuario = await this.senhasApp.autenticar(basic.usuario, basic.senha, req.ip ?? '');
      return usuario && { usuario, via: 'senha-app' };
    }
    const token = (req.cookies as Record<string, unknown> | undefined)?.[COOKIE_SESSAO];
    if (typeof token !== 'string') return null;
    const valida = await this.sessoes.validar(token);
    if (!valida) return null;
    if (valida.renovada) res.cookie(COOKIE_SESSAO, token, this.sessoes.opcoesDoCookie());
    return { usuario: valida.usuario, via: 'sessao', sessaoId: valida.sessao.id };
  }
}

export function lerBasic(cabecalho?: string): { usuario: string; senha: string } | null {
  const m = /^Basic\s+([A-Za-z0-9+/=]+)$/i.exec(cabecalho ?? '');
  if (!m) return null;
  const texto = Buffer.from(m[1]!, 'base64').toString('utf8');
  const i = texto.indexOf(':');
  return i < 0 ? null : { usuario: texto.slice(0, i), senha: texto.slice(i + 1) };
}
