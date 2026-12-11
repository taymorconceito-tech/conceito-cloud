import { Injectable } from '@nestjs/common';
import { DataSource, type EntityManager } from 'typeorm';
import { Espaco, type Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';

/** Regra de acesso da nuvem: todos veem o espaço da empresa; cada um vê só o seu pessoal. */
@Injectable()
export class EspacosService {
  constructor(private readonly banco: DataSource) {}

  async garantirEmpresa(): Promise<void> {
    await this.banco.query(
      `INSERT INTO spaces (tipo, raiz) VALUES ('empresa', 'empresa') ON CONFLICT DO NOTHING`,
    );
  }

  todos(): Promise<Espaco[]> {
    return this.banco.getRepository(Espaco).find();
  }

  doUsuario(usuario: Usuario): Promise<Espaco[]> {
    return this.banco
      .getRepository(Espaco)
      .find({ where: [{ tipo: 'empresa' }, { donoId: usuario.id }], order: { tipo: 'ASC' } });
  }

  /** 404 também para espaço alheio: não confirma que ele existe. */
  async acessivel(
    usuario: Usuario,
    id: string,
    em: EntityManager = this.banco.manager,
  ): Promise<Espaco> {
    const e = await em.getRepository(Espaco).findOneBy({ id });
    if (!e || (e.tipo === 'pessoal' && e.donoId !== usuario.id)) {
      throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');
    }
    return e;
  }
}
