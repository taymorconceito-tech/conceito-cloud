import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import type { EspacoResumo, Item, PaginaDeItens } from '@conceito/shared';
import type { AppDeTeste } from './app.js';

export type Cliente = Awaited<ReturnType<AppDeTeste['entrar']>>['cliente'];

const b64 = (v: string) => Buffer.from(v).toString('base64');
export const meta = (m: Record<string, string>) =>
  Object.entries(m)
    .map(([k, v]) => `${k} ${b64(v)}`)
    .join(',');

/** Atalhos para os testes falarem com a nuvem como um cliente de verdade. */
export async function nuvem(t: AppDeTeste, cliente: Cliente) {
  const espacos: EspacoResumo[] = (await cliente.get('/api/v1/espacos')).body;
  const empresa = espacos.find((e) => e.tipo === 'empresa')!.id;
  const pessoal = espacos.find((e) => e.tipo === 'pessoal')!.id;

  return {
    cliente,
    empresa,
    pessoal,
    /** Envia por tus, criação e conteúdo numa requisição só. */
    enviar(
      nome: string,
      conteudo: string | Buffer,
      {
        pastaId,
        espacoId = empresa,
        etag,
        mtime,
      }: { pastaId?: string; espacoId?: string; etag?: string; mtime?: number } = {},
    ) {
      const corpo = Buffer.from(conteudo);
      return cliente
        .post('/api/v1/uploads')
        .set({
          'Tus-Resumable': '1.0.0',
          'Upload-Length': String(corpo.length),
          'Content-Type': 'application/offset+octet-stream',
          'Upload-Metadata': meta({
            espacoId,
            nome,
            ...(pastaId && { pastaId }),
            ...(etag !== undefined && { etag }),
            ...(mtime !== undefined && { mtime: String(mtime) }),
          }),
        })
        .send(corpo);
    },
    async arquivo(nome: string, conteudo: string, pastaId?: string): Promise<string> {
      const r = await this.enviar(nome, conteudo, { pastaId });
      if (r.status !== 201) throw new Error(`envio falhou: ${r.status} ${r.text}`);
      return r.get('X-Conceito-Item')!;
    },
    async pasta(nome: string, pastaId: string | null = null, espaco = empresa): Promise<string> {
      const r = await cliente.post(`/api/v1/espacos/${espaco}/pastas`).send({ nome, pastaId });
      if (r.status !== 201) throw new Error(`pasta falhou: ${r.status} ${r.text}`);
      return r.body.id;
    },
    async listar(pasta?: string, espaco = empresa): Promise<Item[]> {
      const r = await cliente
        .get(`/api/v1/espacos/${espaco}/itens`)
        .query({ ...(pasta && { pasta }) });
      return (r.body as PaginaDeItens).itens;
    },
    async nomes(pasta?: string, espaco = empresa): Promise<string[]> {
      return (await this.listar(pasta, espaco)).map((i) => i.nome);
    },
    noDisco: (...p: string[]) => join(t.dados, 'arquivos', 'empresa', ...p),
    lerDisco(...p: string[]) {
      return readFile(this.noDisco(...p), 'utf8');
    },
    mudancas: async (since: number) =>
      (await cliente.get('/api/v1/changes').query({ since })).body.mudancas as {
        tipo: string;
        caminho: string;
      }[],
    posicao: async () => (await cliente.get('/api/v1/changes')).body.posicao as number,
  };
}
export type Nuvem = Awaited<ReturnType<typeof nuvem>>;
