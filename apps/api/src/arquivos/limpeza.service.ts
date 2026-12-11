import { Inject, Injectable, Logger } from '@nestjs/common';
import { DataSource, LessThan } from 'typeorm';
import { ItemLixeira, No, TentativaLogin, Versao } from '../banco/entidades.js';
import type { Ambiente } from '../config/ambiente.js';
import { AMBIENTE } from '../config/configuracao.module.js';
import { DiscoService } from './disco.service.js';
import { LixeiraService } from './lixeira.service.js';
import { TransacaoService } from './transacao.service.js';

const haDias = (dias: number) => new Date(Date.now() - dias * 86_400_000);

@Injectable()
export class LimpezaService {
  private readonly log = new Logger(LimpezaService.name);

  constructor(
    private readonly banco: DataSource,
    private readonly disco: DiscoService,
    private readonly lixeira: LixeiraService,
    private readonly transacao: TransacaoService,
    @Inject(AMBIENTE) private readonly env: Ambiente,
  ) {}

  async executar(): Promise<{ lixeira: number; versoes: number }> {
    const r = { lixeira: await this.limparLixeira(), versoes: await this.limparVersoes() };
    await this.limparSemDono();
    await this.banco.getRepository(TentativaLogin).delete({ ultimaFalha: LessThan(haDias(1)) });
    if (r.lixeira || r.versoes) this.log.log({ limpeza: r }, 'Limpeza concluída');
    return r;
  }

  private async limparLixeira(): Promise<number> {
    const vencidos = await this.banco
      .getRepository(ItemLixeira)
      .findBy({ excluidoEm: LessThan(haDias(this.env.LIXEIRA_DIAS)) });
    for (const { id } of vencidos) {
      await this.transacao.executar(async (op) => {
        const item = await op.em.getRepository(ItemLixeira).findOneBy({ id });
        if (item) await this.lixeira.expurgarItem(op, item);
      });
    }
    return vencidos.length;
  }

  /** Passou do número ou dos dias: sai. */
  private limparVersoes(): Promise<number> {
    return this.transacao.executar(async (op) => {
      const velhas: { id: string; caminho: string }[] = await op.em.query(
        `SELECT id, caminho FROM (
           SELECT id, caminho, criado_em, row_number() OVER (PARTITION BY node_id ORDER BY n DESC) AS ordem
           FROM versions
         ) v WHERE ordem > $1 OR criado_em < $2`,
        [this.env.VERSOES_MAX, haDias(this.env.VERSOES_DIAS)],
      );
      if (!velhas.length) return 0;
      await op.em.getRepository(Versao).delete(velhas.map((v) => v.id));
      op.aposConfirmar(async () => {
        for (const v of velhas) await this.disco.apagarTudo(this.disco.absoluto(v.caminho));
      });
      return velhas.length;
    });
  }

  /** Itens apagados direto no disco: não têm arquivo na lixeira, só histórico. */
  private limparSemDono(): Promise<void> {
    return this.transacao.executar(async (op) => {
      const ids: { id: string }[] = await op.em.query(
        `WITH RECURSIVE topo AS (
           SELECT id FROM nodes n WHERE excluido_em < $1 AND parent_id IS NULL
             AND NOT EXISTS (SELECT 1 FROM trash l WHERE l.node_id = n.id)
         ), t AS (
           SELECT id FROM topo UNION SELECT n.id FROM nodes n JOIN t ON n.parent_id = t.id
             WHERE NOT EXISTS (SELECT 1 FROM trash l WHERE l.node_id = n.id)
         ) SELECT id FROM t`,
        [haDias(this.env.LIXEIRA_DIAS)],
      );
      if (!ids.length) return;
      const lista = ids.map((i) => i.id);
      await op.em.query(
        `UPDATE nodes SET parent_id = NULL
         WHERE parent_id = ANY($1) AND id IN (SELECT node_id FROM trash)`,
        [lista],
      );
      await op.em.getRepository(No).delete(lista);
      op.aposConfirmar(async () => {
        for (const id of lista) await this.disco.apagarTudo(this.disco.absoluto('.versoes', id));
      });
    });
  }
}
