import { randomBytes, randomUUID } from 'node:crypto';
import { Injectable } from '@nestjs/common';
import argon2 from 'argon2';
import { DataSource, IsNull } from 'typeorm';
import { SenhaApp, type Usuario } from '../banco/entidades.js';
import { LimiteService } from './limite.service.js';
import { sha256 } from './sessoes.service.js';
import { normalizarEmail, UsuariosService } from './usuarios.service.js';

const VALIDADE_CACHE = 5 * 60_000;
const MAX_CACHE = 1000;

/**
 * Senha de um dispositivo. Formato: `<8 primeiros dígitos do id>-<segredo>`. O começo acha a
 * linha certa no banco, para conferir um hash argon2id só em vez de todos os do usuário.
 */
@Injectable()
export class SenhasAppService {
  /**
   * WebDAV manda a senha em toda requisição, e o argon2id é lento de propósito. Guarda qual
   * senha (por hash) já foi conferida; a revogação continua sendo lida do banco toda vez.
   */
  private readonly conferidas = new Map<string, { id: string; ate: number }>();
  private readonly emAndamento = new Map<string, Promise<string | null>>();

  constructor(
    private readonly banco: DataSource,
    private readonly limite: LimiteService,
    private readonly usuarios: UsuariosService,
  ) {}

  async criar(userId: string, nome: string): Promise<{ registro: SenhaApp; senha: string }> {
    const id = randomUUID();
    const senha = `${id.slice(0, 8)}-${randomBytes(20).toString('hex')}`;
    const repo = this.banco.getRepository(SenhaApp);
    await repo.insert({ id, userId, nome, hash: await argon2.hash(senha) });
    return { registro: await repo.findOneByOrFail({ id }), senha };
  }

  listar(userId: string): Promise<SenhaApp[]> {
    return this.banco
      .getRepository(SenhaApp)
      .find({ where: { userId, revogadaEm: IsNull() }, order: { criadoEm: 'DESC' } });
  }

  async revogar(userId: string, id: string): Promise<boolean> {
    const r = await this.banco
      .getRepository(SenhaApp)
      .update({ id, userId, revogadaEm: IsNull() }, { revogadaEm: new Date() });
    return r.affected === 1;
  }

  async autenticar(email: string, senha: string, ip: string): Promise<Usuario | null> {
    const usuario = await this.usuarios.porEmail(email);
    const chave = sha256(`${normalizarEmail(email)}\0${senha}`);

    const cache = this.conferidas.get(chave);
    let id = cache && cache.ate > Date.now() ? cache.id : null;
    if (!id) {
      // Clientes WebDAV abrem várias conexões juntas: todas esperam a mesma conferência.
      let conferencia = this.emAndamento.get(chave);
      if (!conferencia) {
        conferencia = this.limite
          .tentar([`app:${ip}:${sha256(normalizarEmail(email))}`], () =>
            usuario ? this.conferir(usuario.id, senha) : Promise.resolve(null),
          )
          .finally(() => this.emAndamento.delete(chave));
        this.emAndamento.set(chave, conferencia);
      }
      id = await conferencia;
      if (!id) return null;
      if (this.conferidas.size >= MAX_CACHE) this.conferidas.clear();
      this.conferidas.set(chave, { id, ate: Date.now() + VALIDADE_CACHE });
    }

    const repo = this.banco.getRepository(SenhaApp);
    const registro = await repo.findOneBy({ id, revogadaEm: IsNull() });
    if (!usuario || registro?.userId !== usuario.id) {
      this.conferidas.delete(chave);
      return null;
    }
    if (!registro.ultimoUso || Date.now() - registro.ultimoUso.getTime() > 60_000) {
      await repo.update(id, { ultimoUso: new Date() });
    }
    return usuario;
  }

  private async conferir(userId: string, senha: string): Promise<string | null> {
    const prefixo = /^([0-9a-f]{8})-/.exec(senha)?.[1];
    if (!prefixo) return null;
    const candidatas = await this.banco
      .getRepository(SenhaApp)
      .createQueryBuilder('s')
      .where('s.user_id = :userId AND s.revogada_em IS NULL AND s.id::text LIKE :p', {
        userId,
        p: `${prefixo}-%`,
      })
      .getMany();
    for (const c of candidatas) if (await argon2.verify(c.hash, senha)) return c.id;
    return null;
  }
}
