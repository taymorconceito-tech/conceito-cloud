import { createReadStream } from 'node:fs';
import { once } from 'node:events';
import { pipeline } from 'node:stream/promises';
import { ZipArchive } from 'archiver';
import type { Response } from 'express';
import type { No } from '../banco/entidades.js';
import type { ArvoreService } from './arvore.service.js';
import type { DiscoService } from './disco.service.js';
import { cabecalhosSeguros, disposicao } from './download.js';

/** Envia uma pasta como zip, montado enquanto baixa: não ocupa disco nem memória. */
export async function enviarZip(
  res: Response,
  pasta: No,
  arvore: ArvoreService,
  disco: DiscoService,
): Promise<void> {
  cabecalhosSeguros(res);
  res.setHeader('Content-Type', 'application/zip');
  res.setHeader('Content-Disposition', disposicao('attachment', `${pasta.nome}.zip`));
  res.setHeader('Cache-Control', 'private, no-store');
  // Sem isto, um HEAD leria a pasta inteira do disco para nada.
  if (res.req.method === 'HEAD') {
    res.end();
    return;
  }

  // Sem compressão: quase tudo já vem comprimido (fotos, PDF, Office), e o mini PC agradece.
  const zip = new ZipArchive({ store: true });
  const raiz = await arvore.absolutoDoNo(pasta);
  const montar = async (no: No, absoluto: string, nome: string): Promise<void> => {
    if (res.destroyed) return;
    const pronto = once(zip, 'entry');
    if (no.tipo === 'pasta') {
      zip.append(Buffer.alloc(0), { name: `${nome}/`, type: 'directory', date: no.mtime });
      await pronto;
      for (const f of await arvore.filhos(no.spaceId, no.id)) {
        await montar(f, `${absoluto}/${f.nome}`, `${nome}/${f.nome}`);
      }
      return;
    }
    await disco.conferirSemLinks(absoluto);
    const fluxo = createReadStream(absoluto);
    const soltar = () => fluxo.destroy();
    res.once('close', soltar);
    // Um arquivo por vez: abrir milhares juntos estouraria o limite do sistema.
    fluxo.once('error', (e) => zip.destroy(e));
    zip.append(fluxo, { name: nome, date: no.mtime });
    await pronto;
    res.off('close', soltar);
  };
  const envio = pipeline(zip, res);
  const conteudo = montar(pasta, raiz, pasta.nome).then(() => zip.finalize());
  // Se um lado falha, derruba o outro: um zip pela metade não pode parecer completo.
  conteudo.catch((e) => zip.destroy(e as Error));
  try {
    await Promise.race([envio, Promise.all([conteudo, envio])]);
  } catch (e) {
    // Quem baixa pode desistir no meio: não é erro do servidor.
    if ((e as NodeJS.ErrnoException).code !== 'ERR_STREAM_PREMATURE_CLOSE') throw e;
  }
}
