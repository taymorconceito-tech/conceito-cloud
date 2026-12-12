import { randomUUID } from 'node:crypto';
import { createReadStream } from 'node:fs';
import { join } from 'node:path';
import { Injectable } from '@nestjs/common';
import type { Item, PaginaDeItens, Trilha } from '@conceito/shared';
import { DataSource, IsNull, type EntityManager } from 'typeorm';
import { Espaco, No, type Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { DiscoService } from './disco.service.js';
import { EspacosService } from './espacos.service.js';
import { chaveDoNome, nomeNumerado, validarNome } from './nomes.js';
import { TransacaoService, type Operacao } from './transacao.service.js';

/** Onde um item fica: um espaço e, dentro dele, uma pasta (nula = raiz do espaço). */
export interface Local {
  espacoId: string;
  pastaId: string | null;
}

/** Um local já conferido, com o caminho de nomes desde a raiz do espaço. */
export interface Destino {
  espaco: Espaco;
  pastaId: string | null;
  trilha: Trilha[];
}

const COLACAO = 'COLLATE "pt-x-icu"';

@Injectable()
export class ArvoreService {
  constructor(
    private readonly banco: DataSource,
    private readonly disco: DiscoService,
    private readonly espacos: EspacosService,
    private readonly transacao: TransacaoService,
  ) {}

  // ---------- leitura ----------

  async obter(usuario: Usuario, id: string, em: EntityManager = this.banco.manager): Promise<No> {
    const no = await em.getRepository(No).findOneBy({ id, excluidoEm: IsNull() });
    if (!no) throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');
    await this.espacos.acessivel(usuario, no.spaceId, em);
    return no;
  }

  async destino(
    usuario: Usuario,
    local: Local,
    em: EntityManager = this.banco.manager,
  ): Promise<Destino> {
    const espaco = await this.espacos.acessivel(usuario, local.espacoId, em);
    // O usuário pode ter sido criado pela linha de comando depois da subida do servidor.
    await this.disco.criarPasta(this.disco.absoluto('arquivos', espaco.raiz));
    if (local.pastaId === null) return { espaco, pastaId: null, trilha: [] };
    const pasta = await this.obter(usuario, local.pastaId, em);
    if (pasta.spaceId !== espaco.id) throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');
    if (pasta.tipo !== 'pasta') throw new ErroApp(400, 'nao_e_pasta', 'O destino não é uma pasta');
    return { espaco, pastaId: pasta.id, trilha: await this.trilha(pasta.id, em) };
  }

  /** Nomes da raiz do espaço até o item, inclusive. */
  trilha(id: string, em: EntityManager = this.banco.manager): Promise<Trilha[]> {
    return em.query(
      `WITH RECURSIVE t AS (
         SELECT id, parent_id, nome, 0 AS nivel FROM nodes WHERE id = $1
         UNION ALL
         SELECT n.id, n.parent_id, n.nome, t.nivel + 1 FROM nodes n JOIN t ON n.id = t.parent_id
       ) SELECT id, nome FROM t ORDER BY nivel DESC`,
      [id],
    );
  }

  async caminho(id: string, em?: EntityManager): Promise<string> {
    return (await this.trilha(id, em)).map((t) => t.nome).join('/');
  }

  /** Caminho no disco de um filho de `destino` (ou da própria pasta, sem nome). */
  absoluto(destino: Destino, ...nomes: string[]): string {
    return this.disco.absoluto(
      'arquivos',
      destino.espaco.raiz,
      ...destino.trilha.map((t) => t.nome),
      ...nomes,
    );
  }

  async absolutoDoNo(no: No, em: EntityManager = this.banco.manager): Promise<string> {
    const espaco = await em.getRepository(Espaco).findOneByOrFail({ id: no.spaceId });
    return this.absoluto({ espaco, pastaId: null, trilha: await this.trilha(no.id, em) });
  }

  filho(em: EntityManager, d: Destino, nome: string): Promise<No | null> {
    return em.getRepository(No).findOneBy({
      spaceId: d.espaco.id,
      parentId: d.pastaId ?? IsNull(),
      nomeChave: chaveDoNome(nome),
      excluidoEm: IsNull(),
    });
  }

  /** Acha um item pelo caminho de nomes (WebDAV). Nulo quando não existe. */
  async porCaminho(espaco: Espaco, nomes: string[], em = this.banco.manager): Promise<No | null> {
    let no: No | null = null;
    for (const nome of nomes) {
      if (no && no.tipo !== 'pasta') return null;
      no = await this.filho(em, { espaco, pastaId: no?.id ?? null, trilha: [] }, nome);
      if (!no) return null;
    }
    return no;
  }

  async listar(
    usuario: Usuario,
    local: Local,
    cursor: string | undefined,
    limite: number,
  ): Promise<PaginaDeItens> {
    const d = await this.destino(usuario, local);
    const q = this.banco
      .getRepository(No)
      .createQueryBuilder('n')
      .where('n.space_id = :e AND n.excluido_em IS NULL', { e: d.espaco.id })
      .andWhere('n.parent_id IS NOT DISTINCT FROM :p', { p: d.pastaId });
    const depois = lerCursor(cursor);
    if (depois) {
      q.andWhere(
        `(n.tipo = 'arquivo', n.nome_chave ${COLACAO}) > (:arquivo::boolean, :chave ${COLACAO})`,
        depois,
      );
    }
    const nos = await q
      .orderBy(`n.tipo = 'arquivo'`)
      .addOrderBy(`n.nome_chave ${COLACAO}`)
      .limit(limite + 1)
      .getMany();
    const pagina = nos.slice(0, limite);
    const ultimo = pagina.at(-1);
    return {
      trilha: d.trilha,
      itens: pagina.map(paraItem),
      proximo:
        nos.length > limite && ultimo
          ? Buffer.from(JSON.stringify([ultimo.tipo === 'arquivo', ultimo.nomeChave])).toString(
              'base64url',
            )
          : null,
    };
  }

  /** Filhos diretos, sem paginar (WebDAV Depth 1 e zip de pasta). */
  filhos(spaceId: string, parentId: string | null): Promise<No[]> {
    return this.banco.getRepository(No).find({
      where: { spaceId, parentId: parentId ?? IsNull(), excluidoEm: IsNull() },
      order: { nomeChave: 'ASC' },
    });
  }

  /** Busca por parte do nome, sem diferença de maiúsculas nem de acentos. */
  async buscar(
    usuario: Usuario,
    termo: string,
  ): Promise<(Item & { espacoId: string; caminho: string })[]> {
    const espacos = (await this.espacos.doUsuario(usuario)).map((e) => e.id);
    const alvo = chaveDoNome(termo)
      .normalize('NFD')
      .replace(/[̀-ͯ]/g, '')
      .replace(/[\\%_]/g, '\\$&');
    const nos = await this.banco
      .getRepository(No)
      .createQueryBuilder('n')
      .where('n.space_id = ANY(:espacos) AND n.excluido_em IS NULL', { espacos })
      .andWhere(`regexp_replace(normalize(n.nome_chave, NFD), '[̀-ͯ]', '', 'g') LIKE :alvo`, {
        alvo: `%${alvo}%`,
      })
      .orderBy(`n.nome_chave ${COLACAO}`)
      .limit(100)
      .getMany();
    return Promise.all(
      nos.map(async (n) => ({
        ...paraItem(n),
        espacoId: n.spaceId,
        caminho: await this.caminho(n.id),
      })),
    );
  }

  // ---------- escrita ----------

  criarPasta(usuario: Usuario, local: Local, nomeBruto: string): Promise<No> {
    const nome = validarNome(nomeBruto);
    return this.transacao.executar(async (op) => {
      const d = await this.destino(usuario, local, op.em);
      return this.criarPastaEm(op, d, nome, usuario.id);
    });
  }

  async criarPastaEm(op: Operacao, d: Destino, nome: string, autor: string | null): Promise<No> {
    await this.exigirLivre(op.em, d, nome, true);
    const no = await this.inserir(op.em, d, {
      nome,
      tipo: 'pasta',
      etag: randomUUID(),
      criadoPor: autor,
    });
    await op.criarPasta(this.absoluto(d, nome));
    await op.registrar(no, 'create', caminhoDe(d, nome));
    return no;
  }

  /** Renomeia e/ou muda de pasta (inclusive entre espaços). */
  mover(usuario: Usuario, id: string, para: { nome?: string; local?: Local }): Promise<No> {
    const nomeNovo = para.nome === undefined ? undefined : validarNome(para.nome);
    return this.transacao.executar(async (op) => {
      const no = await this.obter(usuario, id, op.em);
      const nome = nomeNovo ?? no.nome;
      const local = para.local ?? { espacoId: no.spaceId, pastaId: no.parentId };
      const d = await this.destino(usuario, local, op.em);
      if (d.trilha.some((t) => t.id === no.id)) {
        throw new ErroApp(400, 'destino_invalido', 'Uma pasta não pode ir para dentro dela mesma');
      }
      const mesmoLocal = d.espaco.id === no.spaceId && d.pastaId === no.parentId;
      if (mesmoLocal && nome === no.nome) return no;

      const ocupante = await this.filho(op.em, d, nome);
      if (ocupante && ocupante.id !== no.id) {
        throw await this.erroNomeExiste(op.em, d, nome, no.tipo === 'pasta', ocupante);
      }
      const caminhoAntigo = await this.caminho(no.id, op.em);
      const de = await this.absolutoDoNo(no, op.em);
      const mudouDeEspaco = d.espaco.id !== no.spaceId;
      if (mudouDeEspaco) {
        // Para quem sincroniza, sair de um espaço é uma exclusão e entrar no outro, uma criação.
        await op.registrar(no, 'delete', caminhoAntigo);
        // O que já foi excluído de dentro dela fica na lixeira do espaço antigo: quem só vê o novo
        // não pode restaurar o que nunca lhe foi mostrado.
        await op.em.query(
          `WITH RECURSIVE t AS (
             SELECT id FROM nodes WHERE id = $1
             UNION ALL SELECT n.id FROM nodes n JOIN t ON n.parent_id = t.id
           ) UPDATE nodes SET parent_id = NULL
             WHERE id IN (SELECT id FROM t) AND id IN (SELECT node_id FROM trash)`,
          [no.id],
        );
        await op.em.query(
          `WITH RECURSIVE t AS (
             SELECT id FROM nodes WHERE id = $1
             UNION ALL SELECT n.id FROM nodes n JOIN t ON n.parent_id = t.id
           ) UPDATE nodes SET space_id = $2 WHERE id IN (SELECT id FROM t)`,
          [no.id, d.espaco.id],
        );
        // Um link feito para o espaço antigo não pode expor o que agora está em outro.
        await op.em.query(
          `WITH RECURSIVE t AS (
             SELECT id FROM nodes WHERE id = $1
             UNION ALL SELECT n.id FROM nodes n JOIN t ON n.parent_id = t.id
           ) UPDATE share_links SET revogado_em = now()
             WHERE revogado_em IS NULL AND node_id IN (SELECT id FROM t)`,
          [no.id],
        );
      }
      Object.assign(no, {
        spaceId: d.espaco.id,
        parentId: d.pastaId,
        nome,
        nomeChave: chaveDoNome(nome),
        atualizadoEm: new Date(),
      });
      await op.em.getRepository(No).save(no);
      await op.mover(de, this.absoluto(d, nome));
      await op.registrar(no, mudouDeEspaco ? 'create' : 'move', caminhoDe(d, nome));
      return no;
    });
  }

  /** Copia um arquivo ou uma pasta inteira. Sem nome, usa o original (numerado se preciso). */
  async copiar(usuario: Usuario, id: string, local: Local, nomeBruto?: string): Promise<No> {
    const origem = await this.obter(usuario, id);
    const nomePedido = nomeBruto === undefined ? undefined : validarNome(nomeBruto);
    const destino = await this.destino(usuario, local);
    if (destino.trilha.some((t) => t.id === origem.id)) {
      throw new ErroApp(400, 'destino_invalido', 'Uma pasta não pode ir para dentro dela mesma');
    }
    if (nomePedido !== undefined) await this.exigirLivre(this.banco.manager, destino, nomePedido);

    // O trabalho demorado acontece em `.tmp`, sem segurar as outras operações.
    const temporario = this.disco.novoTemporario();
    const nos: Partial<No>[] = [];
    const origemNoDisco = await this.absolutoDoNo(origem);
    try {
      await this.copiarPara(origem, origemNoDisco, temporario, null, nos);
      return await this.transacao.executar(async (op) => {
        const d = await this.destino(usuario, local, op.em);
        const ehPasta = origem.tipo === 'pasta';
        const nome = nomePedido ?? (await this.nomeLivre(op.em, d, origem.nome, ehPasta));
        await this.exigirLivre(op.em, d, nome, ehPasta);
        const [topo, ...resto] = nos;
        const no = await this.inserir(op.em, d, {
          ...topo,
          nome,
          tipo: origem.tipo,
          etag: topo!.etag!,
          criadoPor: usuario.id,
        });
        for (const n of resto) {
          await op.em
            .getRepository(No)
            .insert({ ...n, spaceId: d.espaco.id, criadoPor: usuario.id });
        }
        await op.mover(temporario, this.absoluto(d, nome));
        await op.registrar(no, 'create', caminhoDe(d, nome));
        return no;
      });
    } finally {
      await this.disco.apagarTudo(temporario);
    }
  }

  private async copiarPara(
    origem: No,
    de: string,
    para: string,
    parentId: string | null,
    nos: Partial<No>[],
  ): Promise<void> {
    const id = randomUUID();
    const comum = { id, parentId, nome: origem.nome, nomeChave: origem.nomeChave };
    if (origem.tipo === 'pasta') {
      nos.push({ ...comum, tipo: 'pasta', etag: randomUUID() });
      await this.disco.criarPasta(para);
      for (const f of await this.filhos(origem.spaceId, origem.id)) {
        await this.copiarPara(f, join(de, f.nome), join(para, f.nome), id, nos);
      }
      return;
    }
    await this.disco.conferirSemLinks(de);
    const r = await this.disco.receber(createReadStream(de));
    await this.disco.definirData(r.caminho, origem.mtime);
    await this.disco.mover(r.caminho, para);
    nos.push({
      ...comum,
      tipo: 'arquivo',
      tamanho: r.tamanho,
      sha256: r.sha256,
      etag: r.sha256,
      mtime: origem.mtime,
    });
  }

  // ---------- apoio às outras partes ----------

  async inserir(
    em: EntityManager,
    d: Destino,
    dados: Partial<No> & Pick<No, 'nome' | 'tipo' | 'etag'>,
  ): Promise<No> {
    const repo = em.getRepository(No);
    const id = dados.id ?? randomUUID();
    await repo.insert({
      ...dados,
      id,
      spaceId: d.espaco.id,
      parentId: d.pastaId,
      nomeChave: chaveDoNome(dados.nome),
    });
    return repo.findOneByOrFail({ id });
  }

  async exigirLivre(em: EntityManager, d: Destino, nome: string, ehPasta = false): Promise<void> {
    const existente = await this.filho(em, d, nome);
    if (existente) throw await this.erroNomeExiste(em, d, nome, ehPasta, existente);
  }

  async nomeLivre(em: EntityManager, d: Destino, nome: string, ehPasta: boolean): Promise<string> {
    let candidato = nome;
    for (let n = 2; await this.filho(em, d, candidato); n++) {
      candidato = nomeNumerado(nome, n, ehPasta);
    }
    return candidato;
  }

  private async erroNomeExiste(
    em: EntityManager,
    d: Destino,
    nome: string,
    ehPasta: boolean,
    existente: No,
  ) {
    return new ErroApp(409, 'nome_existe', `Já existe um item chamado "${nome}" nesta pasta`, {
      sugestao: await this.nomeLivre(em, d, nome, ehPasta),
      existente: { id: existente.id, tipo: existente.tipo },
    });
  }

  /** Todos os arquivos e pastas ativos de um espaço (reconciliação). */
  ativos(spaceId: string, em: EntityManager = this.banco.manager): Promise<No[]> {
    return em.getRepository(No).find({ where: { spaceId, excluidoEm: IsNull() } });
  }
}

export const caminhoDe = (d: Destino, nome: string) =>
  [...d.trilha.map((t) => t.nome), nome].join('/');

export const paraItem = (n: No): Item => ({
  id: n.id,
  pastaId: n.parentId,
  nome: n.nome,
  tipo: n.tipo,
  tamanho: n.tamanho,
  etag: n.etag,
  mtime: n.mtime.toISOString(),
});

function lerCursor(cursor?: string): { arquivo: boolean; chave: string } | null {
  if (!cursor) return null;
  try {
    const v: unknown = JSON.parse(Buffer.from(cursor, 'base64url').toString());
    if (Array.isArray(v) && typeof v[0] === 'boolean' && typeof v[1] === 'string') {
      return { arquivo: v[0], chave: v[1] };
    }
  } catch {
    // cai no erro abaixo
  }
  throw new ErroApp(400, 'dados_invalidos', 'Cursor inválido');
}
