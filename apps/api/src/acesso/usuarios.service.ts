import { Injectable } from '@nestjs/common';
import { DataSource } from 'typeorm';
import { Usuario, type Papel } from '../banco/entidades.js';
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
    return repo.save(
      repo.create({ email, nome: dados.nome.trim() || email, papel: dados.papel ?? 'membro' }),
    );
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

  /** Esquece a conta Google vinculada (ex.: o projeto do Firebase foi recriado). */
  async desvincularFirebase(email: string): Promise<boolean> {
    const r = await this.banco
      .getRepository(Usuario)
      .update({ email: normalizarEmail(email) }, { firebaseUid: null });
    return r.affected === 1;
  }
}
