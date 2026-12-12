import { createHash, randomUUID } from 'node:crypto';
import { constants, createReadStream } from 'node:fs';
import {
  copyFile,
  link,
  lstat,
  mkdir,
  open,
  realpath,
  rename,
  rm,
  statfs,
  unlink,
  utimes,
} from 'node:fs/promises';
import { dirname, join, resolve, sep } from 'node:path';
import type { Readable } from 'node:stream';
import { Inject, Injectable } from '@nestjs/common';
import { ErroApp } from '../comum/erros.js';
import type { Ambiente } from '../config/ambiente.js';
import { AMBIENTE } from '../config/configuracao.module.js';

/** Conteúdo completo em `.tmp`, pronto para ir ao destino. */
export interface Recebido {
  caminho: string;
  tamanho: number;
  sha256: string;
}

/** Nunca enche o disco até o fim: o banco e as versões também precisam de espaço. */
export const FOLGA = 200 * 1024 * 1024;
const CONFERIR_ESPACO_A_CADA = 64 * 1024 * 1024;

const codigo = (e: unknown) => (e as NodeJS.ErrnoException).code;

/** Único ponto que toca o disco. Caminhos são sempre relativos a DATA_DIR (ADR 0002). */
@Injectable()
export class DiscoService {
  readonly raiz: string;

  constructor(@Inject(AMBIENTE) env: Ambiente) {
    this.raiz = resolve(env.DATA_DIR);
  }

  /** Transforma um caminho relativo em absoluto e recusa o que sair de DATA_DIR. */
  absoluto(...partes: string[]): string {
    const alvo = resolve(this.raiz, join(...partes));
    if (!alvo.startsWith(this.raiz + sep)) {
      throw new ErroApp(400, 'caminho_invalido', 'Caminho inválido');
    }
    return alvo;
  }

  /** Garante que nenhuma pasta do caminho é um link simbólico para outro lugar. */
  async conferirSemLinks(absoluto: string): Promise<void> {
    const pasta = dirname(absoluto);
    let real: string;
    try {
      real = await realpath(pasta);
    } catch (e) {
      if (codigo(e) === 'ENOENT') {
        throw new ErroApp(409, 'fora_de_sincronia', 'A pasta não está mais no disco');
      }
      throw e;
    }
    const raizReal = await realpath(this.raiz);
    if (real !== raizReal + pasta.slice(this.raiz.length)) {
      throw new ErroApp(400, 'caminho_invalido', 'Caminho inválido');
    }
    const info = await lstat(absoluto).catch(() => null);
    if (info?.isSymbolicLink()) throw new ErroApp(400, 'caminho_invalido', 'Caminho inválido');
  }

  async existe(absoluto: string): Promise<boolean> {
    try {
      await lstat(absoluto);
      return true;
    } catch (e) {
      if (codigo(e) === 'ENOENT') return false;
      throw e;
    }
  }

  novoTemporario(): string {
    return this.absoluto('.tmp', randomUUID());
  }

  /** Grava um fluxo em `.tmp`, calculando o hash no caminho. Em caso de erro, limpa. */
  async receber(fluxo: Readable): Promise<Recebido> {
    const caminho = this.novoTemporario();
    const hash = createHash('sha256');
    let tamanho = 0;
    let desdeAConferencia = 0;
    const arquivo = await open(caminho, 'wx', 0o644);
    try {
      for await (const pedaco of fluxo as AsyncIterable<Buffer>) {
        hash.update(pedaco);
        tamanho += pedaco.length;
        await arquivo.writeFile(pedaco);
        // Nem todo cliente diz o tamanho antes: confere no caminho, para nunca encher o disco.
        if ((desdeAConferencia += pedaco.length) >= CONFERIR_ESPACO_A_CADA) {
          desdeAConferencia = 0;
          if ((await this.espaco()).livre < FOLGA) throw semEspaco();
        }
      }
      await arquivo.sync();
    } catch (e) {
      await arquivo.close();
      await rm(caminho, { force: true });
      throw codigo(e) === 'ENOSPC' ? semEspaco() : e;
    }
    await arquivo.close();
    return { caminho, tamanho, sha256: hash.digest('hex') };
  }

  /** Prepara um arquivo que já está em `.tmp` (envio tus concluído). */
  async examinar(caminho: string): Promise<Recebido> {
    const arquivo = await open(caminho, 'r+');
    try {
      await arquivo.sync();
    } finally {
      await arquivo.close();
    }
    return { caminho, ...(await this.calcularHash(caminho)) };
  }

  async calcularHash(caminho: string): Promise<{ tamanho: number; sha256: string }> {
    const hash = createHash('sha256');
    let tamanho = 0;
    const fluxo = createReadStream(caminho, {
      flags: constants.O_RDONLY | constants.O_NOFOLLOW,
      highWaterMark: 1024 * 1024,
    } as unknown as Parameters<typeof createReadStream>[1]);
    for await (const pedaco of fluxo as AsyncIterable<Buffer>) {
      hash.update(pedaco);
      tamanho += pedaco.length;
    }
    return { tamanho, sha256: hash.digest('hex') };
  }

  async criarPasta(absoluto: string): Promise<void> {
    await mkdir(absoluto, { recursive: true });
  }

  definirData(absoluto: string, data: Date): Promise<void> {
    return utimes(absoluto, data, data);
  }

  async mover(de: string, para: string): Promise<void> {
    await rename(de, para);
    await sincronizarPasta(dirname(para));
    if (dirname(de) !== dirname(para)) await sincronizarPasta(dirname(de));
  }

  /** Dá um segundo nome ao mesmo conteúdo; sem suporte a hard link, copia. */
  async duplicar(de: string, para: string): Promise<void> {
    await mkdir(dirname(para), { recursive: true });
    try {
      await link(de, para);
    } catch (e) {
      if (!['EPERM', 'ENOTSUP', 'EOPNOTSUPP', 'EMLINK', 'ENOSYS'].includes(codigo(e) ?? '')) {
        throw e;
      }
      await copyFile(de, para, constants.COPYFILE_EXCL);
    }
    await sincronizarPasta(dirname(para));
  }

  apagarArquivo(absoluto: string): Promise<void> {
    return unlink(absoluto);
  }

  async apagarTudo(absoluto: string): Promise<void> {
    await rm(absoluto, { recursive: true, force: true });
  }

  async espaco(): Promise<{ total: number; livre: number }> {
    const s = await statfs(this.raiz);
    return { total: s.blocks * s.bsize, livre: s.bavail * s.bsize };
  }
}

export const semEspaco = () =>
  new ErroApp(507, 'sem_espaco', 'Não há espaço livre no servidor para este arquivo');

/** Sem isto, um rename pode se perder numa queda de energia. */
async function sincronizarPasta(pasta: string): Promise<void> {
  const d = await open(pasta, 'r');
  try {
    await d.sync();
  } finally {
    await d.close();
  }
}
