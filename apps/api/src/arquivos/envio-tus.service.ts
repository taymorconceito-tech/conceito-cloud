import { AsyncLocalStorage } from 'node:async_hooks';
import { randomUUID } from 'node:crypto';
import { readdir, stat } from 'node:fs/promises';
import { join } from 'node:path';
import { Injectable, Logger } from '@nestjs/common';
import { FileStore } from '@tus/file-store';
import { Server, type Upload } from '@tus/server';
import type { NextFunction, Request, Response } from 'express';
import { z } from 'zod';
import { AcessoGuard, exigirCsrf } from '../acesso/acesso.guard.js';
import type { Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { ArvoreService } from './arvore.service.js';
import { ConteudoService } from './conteudo.service.js';
import { DiscoService, FOLGA, semEspaco } from './disco.service.js';
import { validarNome } from './nomes.js';

export const ROTA_ENVIOS = '/api/v1/uploads';
/** Um envio parado pode ser retomado por este tempo. */
const VALIDADE = 7 * 86_400_000;
const MEMORIA_CONCLUIDOS = 3_600_000;

/** Metadados que o cliente manda na criação (protocolo tus, `Upload-Metadata`). */
const metadados = z.object({
  espacoId: z.uuid(),
  pastaId: z.uuid().optional(),
  nome: z.string().min(1).max(1000),
  /** Data de modificação original, em milissegundos. */
  mtime: z.coerce.number().int().min(0).max(8.64e15).optional(),
  /** ETag que o cliente conhece; vazia = "não deve existir"; ausente = tanto faz. */
  etag: z
    .string()
    .max(200)
    .nullable() // o servidor tus entrega um metadado vazio como null
    .optional(),
});

/** Envio em pedaços com retomada (ADR 0005). Um envio concluído vira arquivo na hora. */
@Injectable()
export class EnvioTusService {
  private readonly log = new Logger(EnvioTusService.name);
  private readonly quem = new AsyncLocalStorage<Usuario>();
  private readonly finalizando = new Set<string>();
  private readonly concluidos = new Map<
    string,
    { dono: string; tamanho: number; resultado: Record<string, string> }
  >();
  private readonly store: FileStore;
  private readonly servidor: Server;

  constructor(
    private readonly guard: AcessoGuard,
    private readonly arvore: ArvoreService,
    private readonly conteudo: ConteudoService,
    private readonly disco: DiscoService,
  ) {
    const directory = disco.absoluto('.tmp', 'tus');
    // Sem a validade do próprio tus: ele releria o envio depois de já termos movido o arquivo.
    this.store = new FileStore({ directory });
    this.servidor = new Server({
      path: ROTA_ENVIOS,
      datastore: this.store,
      relativeLocation: true,
      allowedOrigins: [],
      namingFunction: () => randomUUID(),
      onIncomingRequest: (_req, id) => this.conferirDono(id),
      onUploadCreate: async (_req, upload) => this.criar(upload),
      onUploadFinish: async (_req, upload) => this.concluir(upload),
      onResponseError: (_req, erro) => this.traduzirErro(erro),
    });
  }

  /** Vai no Express antes do Nest, que leria o corpo da requisição. */
  readonly middleware = (req: Request, res: Response, next: NextFunction): void => {
    this.atender(req, res).catch((e: unknown) => {
      if (!(e instanceof ErroApp)) return next(e);
      res.status(e.getStatus()).json(e.getResponse());
    });
  };

  private async atender(req: Request, res: Response): Promise<void> {
    const acesso = await this.guard.autenticar(req, res);
    if (!acesso) throw new ErroApp(401, 'nao_autenticado', 'Entre para continuar');
    exigirCsrf(req);
    // O servidor tus deixaria baixar por GET um envio pela metade.
    if (req.method === 'GET') throw new ErroApp(405, 'metodo_invalido', 'Método não permitido');

    const id = req.path.slice(1);
    // O servidor tus aceitaria `<id>.json`, que é o registro do envio, sem achar o dono.
    if (id && !/^[0-9a-f-]{36}$/.test(id))
      throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');
    if (req.method === 'HEAD' && this.finalizando.has(id)) {
      throw new ErroApp(423, 'finalizando', 'O envio está sendo finalizado');
    }
    // A resposta final se perdeu na rede: sem isto o cliente reenviaria o arquivo inteiro.
    const pronto = this.concluidos.get(id);
    if (req.method === 'HEAD' && pronto?.dono === acesso.usuario.id) {
      res
        .status(200)
        .set({
          'Tus-Resumable': '1.0.0',
          'Cache-Control': 'no-store',
          'Upload-Offset': String(pronto.tamanho),
          'Upload-Length': String(pronto.tamanho),
          ...pronto.resultado,
        })
        .end();
      return;
    }
    // O Express tira o prefixo da rota; o servidor tus precisa dele.
    req.url = req.originalUrl;
    await this.quem.run(acesso.usuario, () => this.servidor.handle(req, res));
  }

  private async conferirDono(id: string): Promise<void> {
    // Só há registro para conferir depois da criação, que passa por aqui com um id novo.
    const envio = await this.store.getUpload(id).catch(() => null);
    if (!envio) return;
    if (envio.metadata?.dono !== this.quem.getStore()?.id) {
      throw { status_code: 404, body: 'Não encontrado' };
    }
    // Completo e sem registro de conclusão: o servidor caiu antes de finalizar. Responder
    // "completo" faria o cliente achar que o arquivo foi salvo.
    if (envio.offset === envio.size && envio.size > 0 && !this.finalizando.has(id)) {
      await this.store.remove(id);
      throw { status_code: 410, body: 'Envie de novo' };
    }
  }

  private async criar(upload: Upload): Promise<{ metadata: Upload['metadata'] }> {
    const usuario = this.quem.getStore()!;
    const m = metadados.safeParse(upload.metadata ?? {});
    if (!m.success || upload.size === undefined) {
      throw new ErroApp(400, 'dados_invalidos', 'Metadados do envio inválidos');
    }
    // Falha agora, e não depois de enviar 10 GB.
    validarNome(m.data.nome);
    await this.arvore.destino(usuario, {
      espacoId: m.data.espacoId,
      pastaId: m.data.pastaId ?? null,
    });
    if (upload.size + FOLGA > (await this.disco.espaco()).livre) throw semEspaco();
    return { metadata: { ...upload.metadata, dono: usuario.id } };
  }

  private async concluir(upload: Upload) {
    const usuario = this.quem.getStore()!;
    this.finalizando.add(upload.id);
    try {
      const m = metadados.parse(upload.metadata);
      const { no, criado } = await this.conteudo.gravar(
        usuario,
        { espacoId: m.espacoId, pastaId: m.pastaId ?? null },
        m.nome,
        await this.disco.examinar(this.disco.absoluto('.tmp', 'tus', upload.id)),
        {
          mtime: m.mtime === undefined ? undefined : new Date(m.mtime),
          esperada: m.etag === undefined ? undefined : m.etag || null,
        },
      );
      const headers = {
        'X-Conceito-Item': no.id,
        'X-Conceito-Etag': no.etag,
        'X-Conceito-Criado': criado ? '1' : '0',
      };
      this.concluidos.set(upload.id, {
        dono: usuario.id,
        tamanho: upload.size!,
        resultado: headers,
      });
      setTimeout(() => this.concluidos.delete(upload.id), MEMORIA_CONCLUIDOS).unref();
      return { headers };
    } finally {
      // Deu certo ou não, o envio acabou: se falhou, o cliente recomeça em vez de ver "completo".
      await this.disco.apagarTudo(this.disco.absoluto('.tmp', 'tus', upload.id));
      await this.disco.apagarTudo(this.disco.absoluto('.tmp', 'tus', `${upload.id}.json`));
      this.finalizando.delete(upload.id);
    }
  }

  private traduzirErro(erro: Error | { status_code: number; body: string }) {
    if (erro instanceof ErroApp) {
      return { status_code: erro.getStatus(), body: JSON.stringify(erro.getResponse()) };
    }
    if ('status_code' in erro) return undefined;
    this.log.error({ err: erro }, 'Falha num envio');
    return { status_code: 500, body: JSON.stringify({ code: 'erro_interno', message: 'Erro' }) };
  }

  async limparVencidos(): Promise<void> {
    const pasta = this.disco.absoluto('.tmp', 'tus');
    for (const id of (await readdir(pasta)).filter((n) => !n.endsWith('.json'))) {
      const info = await stat(join(pasta, id)).catch(() => null);
      if (!info || Date.now() - info.mtimeMs < VALIDADE || this.finalizando.has(id)) continue;
      await this.disco.apagarTudo(join(pasta, id));
      await this.disco.apagarTudo(join(pasta, `${id}.json`));
    }
  }
}
