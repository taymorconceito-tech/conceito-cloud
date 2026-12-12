import { createReadStream } from 'node:fs';
import { join } from 'node:path';
import { Injectable } from '@nestjs/common';
import { DataSource } from 'typeorm';
import { No, Versao, type Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { ArvoreService, caminhoDe, type Local } from './arvore.service.js';
import { DiscoService, type Recebido } from './disco.service.js';
import { validarNome } from './nomes.js';
import { TransacaoService } from './transacao.service.js';

/**
 * O que o cliente acredita estar no servidor. `undefined`: tanto faz; `null`: o arquivo não
 * deve existir; texto: deve ter esta ETag. Evita que o programa de sincronização passe por
 * cima de uma edição que ele ainda não viu.
 */
export type EtagEsperada = string | null | undefined;

@Injectable()
export class ConteudoService {
  constructor(
    private readonly banco: DataSource,
    private readonly arvore: ArvoreService,
    private readonly disco: DiscoService,
    private readonly transacao: TransacaoService,
  ) {}

  /**
   * Coloca no destino um conteúdo já completo em `.tmp`. Se o arquivo existe, o conteúdo
   * anterior vira versão. O temporário some em qualquer caso.
   */
  async gravar(
    usuario: Usuario,
    local: Local,
    nomeBruto: string,
    novo: Recebido,
    opcoes: { mtime?: Date; esperada?: EtagEsperada } = {},
  ): Promise<{ no: No; criado: boolean }> {
    try {
      const nome = validarNome(nomeBruto);
      const mtime = opcoes.mtime ?? new Date();
      await this.disco.definirData(novo.caminho, mtime);
      return await this.transacao.executar(async (op) => {
        const d = await this.arvore.destino(usuario, local, op.em);
        const atual = await this.arvore.filho(op.em, d, nome);
        if (opcoes.esperada !== undefined && (atual?.etag ?? null) !== opcoes.esperada) {
          throw new ErroApp(412, 'mudou_no_servidor', 'O arquivo mudou no servidor');
        }
        if (!atual) {
          const no = await this.arvore.inserir(op.em, d, {
            nome,
            tipo: 'arquivo',
            tamanho: novo.tamanho,
            sha256: novo.sha256,
            etag: novo.sha256,
            mtime,
            criadoPor: usuario.id,
          });
          await op.mover(novo.caminho, this.arvore.absoluto(d, nome));
          await op.registrar(no, 'create', caminhoDe(d, nome));
          return { no, criado: true };
        }
        if (atual.tipo === 'pasta') {
          throw new ErroApp(409, 'nome_existe', `Já existe uma pasta chamada "${nome}"`);
        }
        if (atual.sha256 === novo.sha256) return { no: atual, criado: false };

        // O nome gravado antes manda: enviar `a.TXT` sobre `a.txt` só troca o conteúdo.
        const destino = this.arvore.absoluto(d, atual.nome);
        let [{ n }] = await op.em.query(
          'SELECT coalesce(max(n), 0) + 1 AS n FROM versions WHERE node_id = $1',
          [atual.id],
        );
        // Sobra de uma queda de energia antes da confirmação: pode ser a única cópia do conteúdo
        // anterior. Fica, com o número dela, até a reconciliação a registrar.
        while (await this.disco.existe(this.disco.absoluto('.versoes', atual.id, String(n)))) n++;
        if (await this.disco.existe(destino)) {
          const vazio = atual.tamanho === 0;
          const caminhoVersao = join('.versoes', atual.id, String(n));
          // O macOS e o Office criam o arquivo vazio e depois gravam: vazio não vira versão.
          if (!vazio)
            await op.em.getRepository(Versao).insert({
              nodeId: atual.id,
              n,
              tamanho: atual.tamanho,
              sha256: atual.sha256!,
              mtime: atual.mtime,
              caminho: caminhoVersao,
              criadoPor: usuario.id,
            });
          await this.salvarConteudo(op.em, atual, novo, mtime);
          const versao = this.disco.absoluto(caminhoVersao);
          await op.substituir(destino, novo.caminho, versao);
          if (vazio) op.aposConfirmar(() => this.disco.apagarArquivo(versao));
        } else {
          await this.salvarConteudo(op.em, atual, novo, mtime);
          await op.mover(novo.caminho, destino);
        }
        await op.registrar(atual, 'update', caminhoDe(d, atual.nome));
        return { no: atual, criado: false };
      });
    } finally {
      await this.disco.apagarTudo(novo.caminho);
    }
  }

  private async salvarConteudo(
    em: DataSource['manager'],
    no: No,
    novo: Recebido,
    mtime: Date,
  ): Promise<void> {
    Object.assign(no, {
      tamanho: novo.tamanho,
      sha256: novo.sha256,
      etag: novo.sha256,
      mtime,
      atualizadoEm: new Date(),
    });
    await em.getRepository(No).save(no);
  }

  /** Muda só a data de modificação, sem criar versão. */
  definirData(usuario: Usuario, id: string, mtime: Date): Promise<void> {
    return this.transacao.executar(async (op) => {
      const no = await this.arvore.obter(usuario, id, op.em);
      await this.disco.definirData(await this.arvore.absolutoDoNo(no, op.em), mtime);
      await op.em.getRepository(No).update(id, { mtime });
    });
  }

  // ---------- versões ----------

  async versoes(usuario: Usuario, id: string): Promise<Versao[]> {
    await this.arvore.obter(usuario, id);
    return this.banco.getRepository(Versao).find({ where: { nodeId: id }, order: { n: 'DESC' } });
  }

  async versao(usuario: Usuario, id: string, versaoId: string): Promise<{ no: No; v: Versao }> {
    const no = await this.arvore.obter(usuario, id);
    const v = await this.banco.getRepository(Versao).findOneBy({ id: versaoId, nodeId: id });
    if (!v) throw new ErroApp(404, 'nao_encontrado', 'Versão não encontrada');
    return { no, v };
  }

  /** A versão atual também é guardada: restaurar nunca perde nada. */
  async restaurarVersao(usuario: Usuario, id: string, versaoId: string): Promise<No> {
    const { no, v } = await this.versao(usuario, id, versaoId);
    const copia = await this.disco.receber(createReadStream(this.disco.absoluto(v.caminho)));
    const local = { espacoId: no.spaceId, pastaId: no.parentId };
    return (await this.gravar(usuario, local, no.nome, copia, { esperada: no.etag })).no;
  }
}
