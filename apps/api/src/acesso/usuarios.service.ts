import { Injectable } from '@nestjs/common';
import { DataSource, IsNull } from 'typeorm';
import { Espaco, SenhaApp, Sessao, Usuario, type Papel } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';

export const normalizarEmail = (email: string) => email.normalize('NFC').trim().toLowerCase();

@Injectable()
export class UsuariosService {
  constructor(private readonly banco: DataSource) {}

  /** Autoriza um e-mail a entrar. É o único lugar que cria usuários. */
  async criar(dados: { email: string; nome: string; papel?: Papel }): Promise<Usuario> {
    const email = normalizarEmail(dados.email);
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      throw new ErroApp(400, 'email_invalido', `E-mail inválido: ${dados.email}`);
    }
    const repo = this.banco.getRepository(Usuario);
    if (await repo.existsBy({ email })) {
      throw new ErroApp(409, 'usuario_existe', `O e-mail ${email} já está autorizado`);
    }
    return this.banco.transaction(async (em) => {
      const usuarios = em.getRepository(Usuario);
      const u = await usuarios.save(
        usuarios.create({
          email,
          nome: dados.nome.trim() || email,
          papel: dados.papel ?? 'membro',
        }),
      );
      // A pasta tem um nome legível, para o backup poder ser lido sem o sistema (ADR 0002).
      const base =
        email
          .split('@')[0]!
          .replace(/[^a-z0-9_-]+/g, '-')
          .slice(0, 50) || 'usuario';
      const espacos = em.getRepository(Espaco);
      let raiz = `pessoal/${base}`;
      for (let n = 2; await espacos.existsBy({ raiz }); n++) raiz = `pessoal/${base}-${n}`;
      await espacos.insert({ tipo: 'pessoal', donoId: u.id, raiz });
      return u;
    });
  }

  porEmail(email: string): Promise<Usuario | null> {
    return this.banco
      .getRepository(Usuario)
      .findOneBy({ email: normalizarEmail(email), ativo: true });
  }

  /** Vincula a conta Google no primeiro login; depois, só aceita a mesma conta. */
  async vincularFirebase(usuario: Usuario, uid: string): Promise<boolean> {
    if (usuario.firebaseUid) return usuario.firebaseUid === uid;
    const r = await this.banco
      .createQueryBuilder()
      .update(Usuario)
      .set({ firebaseUid: uid })
      .where('id = :id AND firebase_uid IS NULL', { id: usuario.id })
      .execute();
    return r.affected === 1;
  }

  /** Corta o acesso de alguém na hora, em todos os aparelhos. Os arquivos ficam. */
  async desativar(email: string): Promise<boolean> {
    return this.banco.transaction(async (em) => {
      const u = await em.getRepository(Usuario).findOneBy({ email: normalizarEmail(email) });
      if (!u) return false;
      await em.getRepository(Usuario).update(u.id, { ativo: false });
      await em.getRepository(Sessao).delete({ userId: u.id });
      await em
        .getRepository(SenhaApp)
        .update({ userId: u.id, revogadaEm: IsNull() }, { revogadaEm: new Date() });
      return true;
    });
  }

  /** Devolve o acesso. As senhas de app revogadas não voltam. */
  async reativar(email: string): Promise<boolean> {
    const r = await this.banco
      .getRepository(Usuario)
      .update({ email: normalizarEmail(email) }, { ativo: true });
    return r.affected === 1;
  }

  /** Esquece a conta Google vinculada (ex.: o projeto do Firebase foi recriado). */
  async desvincularFirebase(email: string): Promise<boolean> {
    const r = await this.banco
      .getRepository(Usuario)
      .update({ email: normalizarEmail(email) }, { firebaseUid: null });
    return r.affected === 1;
  }
}
