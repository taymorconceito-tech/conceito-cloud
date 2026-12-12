import { Injectable, Logger } from '@nestjs/common';
import { DataSource, type EntityManager } from 'typeorm';
import { Mudanca, type No, type TipoMudanca } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { DiscoService } from './disco.service.js';

/** Alterações de disco e banco que valem juntas ou não valem. */
export class Operacao {
  private readonly desfazer: (() => Promise<void>)[] = [];
  private readonly depois: (() => Promise<void>)[] = [];

  constructor(
    readonly em: EntityManager,
    private readonly disco: DiscoService,
  ) {}

  /** Move sem nunca sobrescrever: `rename` apagaria em silêncio um destino existente. */
  async mover(de: string, para: string): Promise<void> {
    await this.disco.conferirSemLinks(de);
    await this.disco.conferirSemLinks(para);
    if (!(await this.disco.existe(de))) {
      throw new ErroApp(409, 'fora_de_sincronia', 'O item não está mais no disco');
    }
    if (await this.disco.existe(para)) {
      throw new ErroApp(409, 'nome_existe', 'Já existe um item com este nome no disco');
    }
    await this.disco.mover(de, para);
    this.desfazer.push(() => this.disco.mover(para, de));
  }

  /**
   * Troca o conteúdo de `destino` por `novo` e guarda o anterior em `versao`. O destino
   * nunca deixa de existir: ou tem o conteúdo antigo, ou o novo.
   */
  async substituir(destino: string, novo: string, versao: string): Promise<void> {
    await this.disco.conferirSemLinks(destino);
    await this.disco.duplicar(destino, versao);
    this.desfazer.push(() => this.disco.apagarArquivo(versao));
    await this.disco.mover(novo, destino);
    // Desfazer roda de trás para a frente: a versão volta ao lugar antes de ser "apagada".
    this.desfazer.pop();
    this.desfazer.push(() => this.disco.mover(versao, destino));
  }

  async criarPasta(absoluto: string): Promise<void> {
    await this.disco.conferirSemLinks(absoluto);
    if (await this.disco.existe(absoluto)) {
      throw new ErroApp(409, 'nome_existe', 'Já existe um item com este nome no disco');
    }
    await this.disco.criarPasta(absoluto);
    this.desfazer.push(() => this.disco.apagarTudo(absoluto));
  }

  /** Para limpezas: só roda se a operação foi confirmada, e uma falha não a desfaz. */
  aposConfirmar(tarefa: () => Promise<void>): void {
    this.depois.push(tarefa);
  }

  async registrar(
    no: Pick<No, 'id' | 'spaceId' | 'etag'>,
    tipo: TipoMudanca,
    caminho: string,
  ): Promise<void> {
    await this.em
      .getRepository(Mudanca)
      .insert({ spaceId: no.spaceId, nodeId: no.id, tipo, caminho, etag: no.etag });
  }

  async reverterDisco(log: Logger): Promise<void> {
    for (const passo of this.desfazer.reverse()) {
      await passo().catch((e) => log.error({ err: e }, 'Falha ao desfazer uma alteração no disco'));
    }
  }

  async concluir(log: Logger): Promise<void> {
    for (const t of this.depois) {
      await t().catch((e) => log.warn({ err: e }, 'Falha numa limpeza'));
    }
  }
}

const TRAVA_DE_ESCRITA = 7_301_001;

@Injectable()
export class TransacaoService {
  private readonly log = new Logger(TransacaoService.name);

  constructor(
    private readonly banco: DataSource,
    private readonly disco: DiscoService,
  ) {}

  /**
   * Uma alteração por vez na nuvem inteira. São operações rápidas (o conteúdo já está em
   * `.tmp`), e assim disco e banco não se desencontram e a sequência de `changes` é
   * confirmada em ordem: quem lê `since=N` nunca perde uma mudança que ainda ia aparecer.
   */
  async executar<T>(fn: (op: Operacao) => Promise<T>): Promise<T> {
    let op: Operacao | undefined;
    let xid = '';
    let resultado: T;
    try {
      resultado = await this.banco.transaction(async (em) => {
        await em.query('SELECT pg_advisory_xact_lock($1)', [TRAVA_DE_ESCRITA]);
        [{ xid }] = await em.query('SELECT pg_current_xact_id()::text AS xid');
        op = new Operacao(em, this.disco);
        try {
          return (resultado = await fn(op));
        } catch (e) {
          // Ainda com a trava: ninguém vê o disco pela metade.
          await op.reverterDisco(this.log);
          op = undefined;
          throw e;
        }
      });
    } catch (e) {
      if (!op) throw e;
      // Falhou na própria confirmação. Se só a resposta se perdeu, o banco já tem a mudança, e
      // desfazer o disco trocaria o conteúdo novo pelo antigo.
      const fim = await this.desfecho(xid);
      if (fim === 'aborted') await op.reverterDisco(this.log);
      if (fim !== 'committed') throw e;
      resultado = resultado!;
    }
    await op!.concluir(this.log);
    return resultado;
  }

  /** Como a transação terminou. Sem resposta do banco, nada se desfaz: a reconciliação acerta. */
  private async desfecho(xid: string): Promise<string | null> {
    for (let n = 0; n < 10; n++) {
      if (n) await new Promise((ok) => setTimeout(ok, 500));
      try {
        const [{ fim }] = await this.banco.query('SELECT pg_xact_status($1::xid8) AS fim', [xid]);
        if (fim !== 'in progress') return fim;
      } catch {
        // O banco ainda está voltando.
      }
    }
    this.log.error('O banco não disse se a última alteração valeu; o disco ficou como estava');
    return null;
  }
}
