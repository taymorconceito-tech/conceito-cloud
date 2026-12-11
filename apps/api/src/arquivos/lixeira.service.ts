import { randomUUID } from 'node:crypto';
import { join } from 'node:path';
import { Injectable } from '@nestjs/common';
import { DataSource, In, IsNull } from 'typeorm';
import { Espaco, ItemLixeira, No, type Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { ArvoreService, caminhoDe, type Destino, type Local } from './arvore.service.js';
import { DiscoService } from './disco.service.js';
import { EspacosService } from './espacos.service.js';
import { chaveDoNome } from './nomes.js';
import { TransacaoService, type Operacao } from './transacao.service.js';

/**
 * O item e tudo abaixo dele, menos o que já estava na lixeira por conta própria (que tem a
 * sua linha em `trash` e os seus arquivos em outra pasta).
 */
const SUBARVORE = `
  WITH RECURSIVE t AS (
    SELECT id FROM nodes WHERE id = $1
    UNION ALL
    SELECT n.id FROM nodes n JOIN t ON n.parent_id = t.id
    WHERE NOT EXISTS (SELECT 1 FROM trash l WHERE l.node_id = n.id)
  )`;

@Injectable()
export class LixeiraService {
  constructor(
    private readonly banco: DataSource,
    private readonly arvore: ArvoreService,
    private readonly disco: DiscoService,
    private readonly espacos: EspacosService,
    private readonly transacao: TransacaoService,
  ) {}

  /** Devolve o id do item na lixeira. */
  excluir(usuario: Usuario, id: string, esperada?: string): Promise<string> {
    return this.transacao.executar(async (op) => {
      const no = await this.arvore.obter(usuario, id, op.em);
      if (esperada !== undefined && no.etag !== esperada) {
        throw new ErroApp(412, 'mudou_no_servidor', 'O arquivo mudou no servidor');
      }
      return this.excluirNo(op, no, usuario.id);
    });
  }

  async excluirNo(op: Operacao, no: No, autor: string | null): Promise<string> {
    const caminhoOriginal = await this.arvore.caminho(no.id, op.em);
    const de = await this.arvore.absolutoDoNo(no, op.em);
    const id = randomUUID();
    const caminho = join('.lixeira', id, no.nome);
    await this.marcarExcluidos(op, no.id);
    await op.em.getRepository(ItemLixeira).insert({
      id,
      nodeId: no.id,
      spaceId: no.spaceId,
      caminhoOriginal,
      caminho,
      excluidoPor: autor,
    });
    await op.criarPasta(this.disco.absoluto('.lixeira', id));
    await op.mover(de, this.disco.absoluto(caminho));
    await op.registrar(no, 'delete', caminhoOriginal);
    return id;
  }

  async marcarExcluidos(op: Operacao, id: string): Promise<void> {
    await op.em.query(
      `${SUBARVORE}, marcados AS (
         UPDATE nodes SET excluido_em = now() WHERE id IN (SELECT id FROM t) RETURNING id
       ) UPDATE share_links SET revogado_em = now()
         WHERE revogado_em IS NULL AND node_id IN (SELECT id FROM marcados)`,
      [id],
    );
  }

  async listar(usuario: Usuario): Promise<(ItemLixeira & { no: No })[]> {
    const espacos = (await this.espacos.doUsuario(usuario)).map((e) => e.id);
    const itens = await this.banco
      .getRepository(ItemLixeira)
      .find({ where: { spaceId: In(espacos) }, order: { excluidoEm: 'DESC' }, take: 1000 });
    const nos = await this.banco.getRepository(No).findBy({ id: In(itens.map((i) => i.nodeId)) });
    const porId = new Map(nos.map((n) => [n.id, n]));
    return itens.map((i) => ({ ...i, no: porId.get(i.nodeId)! }));
  }

  private async obter(op: Operacao, usuario: Usuario, id: string): Promise<ItemLixeira> {
    const item = await op.em.getRepository(ItemLixeira).findOneBy({ id });
    if (!item) throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');
    await this.espacos.acessivel(usuario, item.spaceId, op.em);
    return item;
  }

  /** Volta para o caminho original, recriando as pastas que não existem mais. */
  restaurar(usuario: Usuario, id: string): Promise<No> {
    return this.transacao.executar(async (op) => {
      const item = await this.obter(op, usuario, id);
      const repo = op.em.getRepository(No);
      const no = await repo.findOneByOrFail({ id: item.nodeId });
      const d = await this.localParaRestaurar(op, usuario, item, no);
      const nome = await this.arvore.nomeLivre(op.em, d, no.nome, no.tipo === 'pasta');

      await op.em.query(
        `${SUBARVORE} UPDATE nodes SET excluido_em = NULL WHERE id IN (SELECT id FROM t)
           AND id <> $1`,
        [no.id],
      );
      await op.em.getRepository(ItemLixeira).delete(item.id);
      Object.assign(no, {
        parentId: d.pastaId,
        nome,
        nomeChave: chaveDoNome(nome),
        excluidoEm: null,
        atualizadoEm: new Date(),
      });
      await repo.save(no);
      await op.mover(this.disco.absoluto(item.caminho), this.arvore.absoluto(d, nome));
      await op.registrar(no, 'restore', caminhoDe(d, nome));
      op.aposConfirmar(() => this.disco.apagarTudo(this.disco.absoluto('.lixeira', item.id)));
      return no;
    });
  }

  private async localParaRestaurar(
    op: Operacao,
    usuario: Usuario,
    item: ItemLixeira,
    no: No,
  ): Promise<Destino> {
    const naRaiz: Local = { espacoId: item.spaceId, pastaId: null };
    if (no.parentId) {
      // A pasta pode ter sido renomeada: se ainda existe, é para ela que o item volta.
      const pasta = await op.em
        .getRepository(No)
        .findOneBy({ id: no.parentId, excluidoEm: IsNull() });
      if (pasta) return this.arvore.destino(usuario, { ...naRaiz, pastaId: pasta.id }, op.em);
    }
    let d = await this.arvore.destino(usuario, naRaiz, op.em);
    for (const nome of item.caminhoOriginal.split('/').slice(0, -1)) {
      const existente = await this.arvore.filho(op.em, d, nome);
      if (existente && existente.tipo !== 'pasta') break;
      const pasta = existente ?? (await this.arvore.criarPastaEm(op, d, nome, usuario.id));
      d = { ...d, pastaId: pasta.id, trilha: [...d.trilha, { id: pasta.id, nome: pasta.nome }] };
    }
    return d;
  }

  /** Apaga para sempre, com as versões. */
  expurgar(usuario: Usuario, id: string): Promise<void> {
    return this.transacao.executar(async (op) => {
      await this.expurgarItem(op, await this.obter(op, usuario, id));
    });
  }

  async expurgarItem(op: Operacao, item: ItemLixeira): Promise<void> {
    const ids: string[] = (await op.em.query(`${SUBARVORE} SELECT id FROM t`, [item.nodeId])).map(
      (l: { id: string }) => l.id,
    );
    // Itens excluídos antes, de dentro desta pasta, continuam restauráveis pelo caminho original.
    await op.em.query(
      `UPDATE nodes SET parent_id = NULL
       WHERE parent_id = ANY($1) AND id IN (SELECT node_id FROM trash) AND id <> $2`,
      [ids, item.nodeId],
    );
    await op.em.getRepository(No).delete({ id: item.nodeId });
    op.aposConfirmar(async () => {
      await this.disco.apagarTudo(this.disco.absoluto('.lixeira', item.id));
      for (const n of ids) await this.disco.apagarTudo(this.disco.absoluto('.versoes', n));
    });
  }

  async esvaziar(usuario: Usuario, espacoId: string): Promise<number> {
    const espaco: Espaco = await this.espacos.acessivel(usuario, espacoId);
    const itens = await this.banco.getRepository(ItemLixeira).findBy({ spaceId: espaco.id });
    for (const i of itens) {
      await this.transacao.executar(async (op) => {
        const ainda = await op.em.getRepository(ItemLixeira).findOneBy({ id: i.id });
        if (ainda) await this.expurgarItem(op, ainda);
      });
    }
    return itens.length;
  }
}
