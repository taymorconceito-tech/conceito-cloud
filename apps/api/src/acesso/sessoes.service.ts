import { createHash, randomBytes } from 'node:crypto';
import { Inject, Injectable } from '@nestjs/common';
import type { CookieOptions } from 'express';
import { DataSource, LessThan, MoreThan } from 'typeorm';
import { Sessao, Usuario } from '../banco/entidades.js';
import type { Ambiente } from '../config/ambiente.js';
import { AMBIENTE } from '../config/configuracao.module.js';

export const sha256 = (v: string, formato: 'hex' | 'base64url' = 'hex') =>
  createHash('sha256').update(v).digest(formato);

/** `__Host-` obriga o navegador a exigir Secure, Path=/ e nenhum Domain. */
export const COOKIE_SESSAO = '__Host-sessao';
const DIA = 86_400_000;
const RENOVAR_A_CADA = 3_600_000;

@Injectable()
export class SessoesService {
  constructor(
    private readonly banco: DataSource,
    @Inject(AMBIENTE) private readonly env: Ambiente,
  ) {}

  private get validade() {
    return this.env.SESSAO_DIAS * DIA;
  }

  opcoesDoCookie(): CookieOptions {
    return { httpOnly: true, secure: true, sameSite: 'lax', path: '/', maxAge: this.validade };
  }

  /** Devolve o token, que só existe no cookie: o banco guarda o hash. */
  async criar(usuario: Usuario, origem: { ip?: string; userAgent?: string }): Promise<string> {
    const token = randomBytes(32).toString('base64url');
    const repo = this.banco.getRepository(Sessao);
    await repo.delete({ expiraEm: LessThan(new Date()) });
    await repo.insert({
      tokenHash: sha256(token),
      userId: usuario.id,
      expiraEm: new Date(Date.now() + this.validade),
      ip: origem.ip ?? null,
      userAgent: origem.userAgent?.slice(0, 300) ?? null,
    });
    return token;
  }

  async validar(
    token: string,
  ): Promise<{ sessao: Sessao; usuario: Usuario; renovada: boolean } | null> {
    const repo = this.banco.getRepository(Sessao);
    const agora = new Date();
    const sessao = await repo.findOneBy({ tokenHash: sha256(token), expiraEm: MoreThan(agora) });
    if (!sessao) return null;
    const usuario = await this.banco
      .getRepository(Usuario)
      .findOneBy({ id: sessao.userId, ativo: true });
    if (!usuario) return null;

    // Renova no máximo uma vez por hora, para não gravar no banco a cada requisição.
    const renovada = agora.getTime() - sessao.ultimoUso.getTime() > RENOVAR_A_CADA;
    if (renovada) {
      await repo.update(sessao.id, {
        ultimoUso: agora,
        expiraEm: new Date(agora.getTime() + this.validade),
      });
    }
    return { sessao, usuario, renovada };
  }

  listar(userId: string): Promise<Sessao[]> {
    return this.banco.getRepository(Sessao).find({
      where: { userId, expiraEm: MoreThan(new Date()) },
      order: { ultimoUso: 'DESC' },
    });
  }

  async encerrar(userId: string, id: string): Promise<boolean> {
    return (await this.banco.getRepository(Sessao).delete({ id, userId })).affected === 1;
  }
}
