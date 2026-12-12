import { Injectable } from '@nestjs/common';
import type { PaginaDeMudancas } from '@conceito/shared';
import { DataSource, In, MoreThan } from 'typeorm';
import { Mudanca, type Usuario } from '../banco/entidades.js';
import { EspacosService } from './espacos.service.js';

@Injectable()
export class MudancasService {
  constructor(
    private readonly banco: DataSource,
    private readonly espacos: EspacosService,
  ) {}

  /**
   * Uma mudança em pasta vale para tudo dentro dela (há uma linha só, a da pasta). Sem
   * `desde`, devolve apenas a posição atual: o cliente a guarda e então lista a árvore.
   */
  async desde(usuario: Usuario, desde: number | null, limite: number): Promise<PaginaDeMudancas> {
    const [{ geracao }] = await this.banco.query('SELECT geracao FROM nuvem');
    const repo = this.banco.getRepository(Mudanca);
    if (desde === null) {
      const [{ seq }] = await this.banco.query('SELECT coalesce(max(seq), 0) AS seq FROM changes');
      return { mudancas: [], posicao: Number(seq), temMais: false, geracao };
    }
    const espacos = (await this.espacos.doUsuario(usuario)).map((e) => e.id);
    const linhas = await repo.find({
      where: { spaceId: In(espacos), seq: MoreThan(String(desde)) },
      order: { seq: 'ASC' },
      take: limite + 1,
    });
    const pagina = linhas.slice(0, limite);
    return {
      mudancas: pagina.map((m) => ({
        seq: Number(m.seq),
        espacoId: m.spaceId,
        itemId: m.nodeId,
        tipo: m.tipo,
        caminho: m.caminho,
        etag: m.etag,
        quando: m.quando.toISOString(),
      })),
      posicao: pagina.length ? Number(pagina.at(-1)!.seq) : desde,
      temMais: linhas.length > limite,
      geracao,
    };
  }
}
