import { randomUUID } from 'node:crypto';
import type { Dirent } from 'node:fs';
import { lstat, readdir, stat, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { Injectable, Logger } from '@nestjs/common';
import { DataSource, IsNull } from 'typeorm';
import { No, Versao } from '../banco/entidades.js';
import { ArvoreService, caminhoDe, type Destino } from './arvore.service.js';
import { DiscoService } from './disco.service.js';
import { EspacosService } from './espacos.service.js';
import { LixeiraService } from './lixeira.service.js';
import { chaveDoNome, nomeValido } from './nomes.js';
import { TransacaoService } from './transacao.service.js';

export interface ResultadoReconciliacao {
  novos: number;
  alterados: number;
  sumidos: number;
  /** Verdadeiro quando sumiram itens demais e nada foi marcado como excluído. */
  pausada: boolean;
  avisos: string[];
}

const MARCA = '.conceito-cloud';
const SOBRA_MAXIMA = 30 * 86_400_000;

/** Acerta o banco quando alguém mexe nos arquivos direto no disco (ADR 0002). */
@Injectable()
export class ReconciliacaoService {
  private readonly log = new Logger(ReconciliacaoService.name);
  private emAndamento?: Promise<ResultadoReconciliacao>;

  constructor(
    private readonly banco: DataSource,
    private readonly arvore: ArvoreService,
    private readonly disco: DiscoService,
    private readonly espacos: EspacosService,
    private readonly lixeira: LixeiraService,
    private readonly transacao: TransacaoService,
  ) {}

  /** Prepara DATA_DIR na subida e se recusa a trabalhar num disco que não é o nosso. */
  async prepararDisco(): Promise<void> {
    await this.disco.criarPasta(this.disco.raiz);
    const marca = this.disco.absoluto(MARCA);
    if (!(await this.disco.existe(marca))) {
      // Disco de dados não montado: sem esta trava, tudo pareceria ter sido apagado.
      if (await this.banco.getRepository(No).existsBy({})) {
        throw new Error(
          `DATA_DIR está sem o arquivo ${MARCA}, mas o banco já tem arquivos. O disco de dados ` +
            `está montado? Se a pasta é mesmo a certa, crie ${MARCA} dentro dela e suba de novo.`,
        );
      }
      await writeFile(marca, 'Pasta de dados da Conceito Cloud. Não apague este arquivo.\n');
    }
    for (const p of ['arquivos', '.versoes', '.lixeira', '.tmp', '.tmp/tus']) {
      await this.disco.criarPasta(this.disco.absoluto(p));
    }
    await this.espacos.garantirEmpresa();
    for (const e of await this.espacos.todos()) {
      await this.disco.criarPasta(this.disco.absoluto('arquivos', e.raiz));
    }
    // Na subida nenhuma gravação está em curso; os envios tus podem ser retomados e ficam.
    for (const nome of await readdir(this.disco.absoluto('.tmp'))) {
      if (nome !== 'tus') await this.disco.apagarTudo(this.disco.absoluto('.tmp', nome));
    }
  }

  executar(forcar = false): Promise<ResultadoReconciliacao> {
    this.emAndamento ??= this.reconciliar(forcar).finally(() => (this.emAndamento = undefined));
    return this.emAndamento;
  }

  private async reconciliar(forcar: boolean): Promise<ResultadoReconciliacao> {
    const r: ResultadoReconciliacao = {
      novos: 0,
      alterados: 0,
      sumidos: 0,
      pausada: false,
      avisos: [],
    };
    const sumidos: No[] = [];
    for (const espaco of await this.espacos.todos()) {
      await this.pasta({ espaco, pastaId: null, trilha: [] }, r, sumidos);
    }
    await this.tratarSumidos(sumidos, forcar, r);
    await this.sobras(r);
    if (r.novos || r.alterados || r.sumidos || r.pausada || r.avisos.length) {
      this.log.warn({ reconciliacao: r }, 'O disco tinha mudanças feitas por fora');
    }
    return r;
  }

  private async pasta(d: Destino, r: ResultadoReconciliacao, sumidos: No[]): Promise<void> {
    const absoluto = this.arvore.absoluto(d);
    let entradas: Dirent[];
    try {
      entradas = await readdir(absoluto, { withFileTypes: true });
    } catch (e) {
      // A pasta foi movida ou excluída enquanto líamos: a operação já cuidou do banco.
      if ((e as NodeJS.ErrnoException).code === 'ENOENT') return;
      throw e;
    }
    const nos = new Map(
      (await this.arvore.filhos(d.espaco.id, d.pastaId)).map((n) => [n.nomeChave, n]),
    );
    const vistos = new Set<string>();

    for (const entrada of entradas) {
      const caminho = caminhoDe(d, entrada.name);
      if (!entrada.isFile() && !entrada.isDirectory()) {
        r.avisos.push(`Ignorado (não é arquivo nem pasta): ${caminho}`);
        continue;
      }
      const nome = entrada.name.normalize('NFC');
      const chave = chaveDoNome(nome);
      if (!nomeValido(nome)) {
        r.avisos.push(`Ignorado (nome inválido no Windows): ${caminho}`);
        continue;
      }
      if (vistos.has(chave)) {
        r.avisos.push(`Ignorado (outro item só muda maiúsculas): ${caminho}`);
        continue;
      }
      vistos.add(chave);

      let no: No | null = nos.get(chave) ?? null;
      const tipo = entrada.isDirectory() ? 'pasta' : 'arquivo';
      if (no && no.tipo !== tipo) {
        sumidos.push(no);
        r.avisos.push(`Mudou de tipo; entra na próxima reconciliação: ${caminho}`);
        continue;
      }
      if (nome !== entrada.name) {
        const de = join(absoluto, entrada.name);
        const para = join(absoluto, nome);
        await this.transacao.executar((op) => op.mover(de, para));
      }
      if (!no || no.nome !== nome) no = await this.registrarEntrada(d, nome, tipo, no, r);
      if (!no) continue;
      if (tipo === 'pasta') {
        const trilha = [...d.trilha, { id: no.id, nome }];
        await this.pasta({ ...d, pastaId: no.id, trilha }, r, sumidos);
      } else {
        await this.conferirConteudo(d, no, r);
      }
    }
    for (const [chave, no] of nos) if (!vistos.has(chave)) sumidos.push(no);
  }

  /** Cria o item que só existia no disco, ou acerta maiúsculas trocadas por fora. */
  private async registrarEntrada(
    d: Destino,
    nome: string,
    tipo: No['tipo'],
    conhecido: No | null,
    r: ResultadoReconciliacao,
  ): Promise<No | null> {
    const absoluto = this.arvore.absoluto(d, nome);
    const lido =
      tipo === 'arquivo' && !conhecido
        ? { ...(await this.disco.calcularHash(absoluto)), mtime: (await stat(absoluto)).mtime }
        : null;
    return this.transacao.executar(async (op) => {
      // Entre a leitura e a trava, uma operação normal pode já ter resolvido.
      const atual = await this.arvore.filho(op.em, d, nome);
      if (!(await this.disco.existe(absoluto))) return null;
      if (atual) {
        if (atual.nome !== nome && atual.id === conhecido?.id) {
          atual.nome = nome;
          await op.em.getRepository(No).save(atual);
          await op.registrar(atual, 'move', caminhoDe(d, nome));
          r.alterados++;
        }
        return atual;
      }
      if (conhecido) return null;
      const no = await this.arvore.inserir(op.em, d, {
        nome,
        tipo,
        etag: lido?.sha256 ?? randomUUID(),
        ...(lido ?? {}),
      });
      await op.registrar(no, 'create', caminhoDe(d, nome));
      r.novos++;
      return no;
    });
  }

  private async conferirConteudo(d: Destino, no: No, r: ResultadoReconciliacao): Promise<void> {
    const absoluto = this.arvore.absoluto(d, no.nome);
    const igual = async (n: No) => {
      const s = await lstat(absoluto).catch(() => null);
      // A data passa por ponto flutuante no sistema de arquivos: tolera 2 ms.
      return !s || (s.size === n.tamanho && Math.abs(s.mtimeMs - n.mtime.getTime()) <= 2);
    };
    if (await igual(no)) return;
    const { mtime } = await stat(absoluto);
    const lido = await this.disco.calcularHash(absoluto);
    await this.transacao.executar(async (op) => {
      const repo = op.em.getRepository(No);
      const atual = await repo.findOneBy({ id: no.id, excluidoEm: IsNull() });
      if (!atual || atual.etag !== no.etag || (await igual(atual))) return;
      const mudou = atual.sha256 !== lido.sha256;
      Object.assign(atual, lido, { mtime, etag: lido.sha256, atualizadoEm: new Date() });
      await repo.save(atual);
      if (!mudou) return;
      await op.registrar(atual, 'update', caminhoDe(d, atual.nome));
      r.alterados++;
    });
  }

  /**
   * Itens que estão no banco e não no disco. Se forem muitos, é mais provável um problema no
   * disco do que uma exclusão: para e avisa, senão a exclusão chegaria aos PCs sincronizados.
   */
  private async tratarSumidos(
    sumidos: No[],
    forcar: boolean,
    r: ResultadoReconciliacao,
  ): Promise<void> {
    if (!sumidos.length) return;
    const [{ afetados }] = await this.banco.query(
      `WITH RECURSIVE t AS (
         SELECT id FROM nodes WHERE id = ANY($1)
         UNION SELECT n.id FROM nodes n JOIN t ON n.parent_id = t.id WHERE n.excluido_em IS NULL
       ) SELECT count(*)::int AS afetados FROM t`,
      [sumidos.map((n) => n.id)],
    );
    const total = await this.banco.getRepository(No).countBy({ excluidoEm: IsNull() });
    const limite = Math.max(10, Math.min(50, Math.floor(total * 0.2)));
    if (afetados > limite && !forcar) {
      r.pausada = true;
      r.avisos.push(`${afetados} de ${total} itens sumiram do disco. Nada foi alterado.`);
      return;
    }
    for (const s of sumidos) {
      await this.transacao.executar(async (op) => {
        const repo = op.em.getRepository(No);
        const no = await repo.findOneBy({ id: s.id, excluidoEm: IsNull() });
        if (!no) return;
        const absoluto = await this.arvore.absolutoDoNo(no, op.em);
        const info = await lstat(absoluto).catch(() => null);
        if (info && info.isDirectory() === (no.tipo === 'pasta')) return;
        const caminho = await this.arvore.caminho(no.id, op.em);
        await this.lixeira.marcarExcluidos(op, no.id);
        // Solta da pasta: se ela for à lixeira e voltar, este item não volta junto sem arquivo.
        await repo.update(no.id, { parentId: null });
        await op.registrar(no, 'delete', caminho);
        r.sumidos++;
      });
    }
  }

  /**
   * Sobras de uma queda no meio de uma operação. Nunca apaga de imediato: uma versão sem
   * registro é readotada, e o que não tem dono fica 30 dias antes de sair.
   */
  private async sobras(r: ResultadoReconciliacao): Promise<void> {
    for (const nodeId of await readdir(this.disco.absoluto('.versoes'))) {
      const pasta = this.disco.absoluto('.versoes', nodeId);
      const [no] = await this.banco.query('SELECT sha256 FROM nodes WHERE id::text = $1', [nodeId]);
      if (!no) {
        await this.apagarSeVelha(pasta, r);
        continue;
      }
      for (const n of await readdir(pasta)) {
        if (!/^\d+$/.test(n)) continue;
        const caminho = join('.versoes', nodeId, n);
        if (await this.banco.getRepository(Versao).existsBy({ caminho })) continue;
        const absoluto = this.disco.absoluto(caminho);
        const { mtime } = await stat(absoluto);
        const lido = await this.disco.calcularHash(absoluto);
        await this.transacao.executar(async (op) => {
          const repo = op.em.getRepository(Versao);
          if (await repo.existsBy({ caminho })) return;
          const dono = await op.em.getRepository(No).findOneBy({ id: nodeId });
          if (!dono) return;
          if (dono.sha256 === lido.sha256) {
            op.aposConfirmar(() => this.disco.apagarArquivo(absoluto));
            return;
          }
          await repo.insert({ nodeId, n: Number(n), ...lido, mtime, caminho });
        });
      }
    }
    for (const id of await readdir(this.disco.absoluto('.lixeira'))) {
      const [item] = await this.banco.query('SELECT 1 FROM trash WHERE id::text = $1', [id]);
      if (!item) await this.apagarSeVelha(this.disco.absoluto('.lixeira', id), r);
    }
  }

  private async apagarSeVelha(pasta: string, r: ResultadoReconciliacao): Promise<void> {
    const info = await stat(pasta).catch(() => null);
    if (!info) return;
    if (Date.now() - info.mtimeMs > SOBRA_MAXIMA) await this.disco.apagarTudo(pasta);
    else r.avisos.push(`Sobra sem registro, será apagada em 30 dias: ${pasta}`);
  }
}
