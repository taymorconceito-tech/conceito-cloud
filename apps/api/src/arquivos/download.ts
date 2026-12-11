import { extname } from 'node:path';
import type { Response } from 'express';
import { ErroApp } from '../comum/erros.js';

/**
 * Tipos que o navegador pode abrir na nossa origem sem executar código. HTML e SVG ficam de
 * fora de propósito: abertos aqui, rodariam com a sessão da pessoa.
 */
const TIPOS_SEGUROS: Record<string, string> = {
  '.pdf': 'application/pdf',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.gif': 'image/gif',
  '.webp': 'image/webp',
  '.avif': 'image/avif',
  '.bmp': 'image/bmp',
  '.mp4': 'video/mp4',
  '.m4v': 'video/mp4',
  '.mov': 'video/quicktime',
  '.webm': 'video/webm',
  '.mp3': 'audio/mpeg',
  '.m4a': 'audio/mp4',
  '.ogg': 'audio/ogg',
  '.wav': 'audio/wav',
  '.txt': 'text/plain; charset=utf-8',
};

export function tipoSeguro(nome: string): string | null {
  return TIPOS_SEGUROS[extname(nome).toLowerCase()] ?? null;
}

export function disposicao(tipo: 'inline' | 'attachment', nome: string): string {
  // Versão em ASCII para clientes antigos; o nome de verdade vai em filename* (RFC 5987).
  const ascii = nome.replace(/[^\x20-\x7e]/g, '_').replace(/["\\%]/g, '_');
  const utf8 = encodeURIComponent(nome).replace(
    /['()*]/g,
    (c) => `%${c.charCodeAt(0).toString(16).toUpperCase()}`,
  );
  return `${tipo}; filename="${ascii}"; filename*=UTF-8''${utf8}`;
}

/** Cabeçalhos que impedem um arquivo enviado por alguém de virar página ativa. */
export function cabecalhosSeguros(res: Response): void {
  res.setHeader('X-Content-Type-Options', 'nosniff');
  res.setHeader(
    'Content-Security-Policy',
    "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'self'",
  );
}

/** Envia um arquivo com Range, If-Range e If-None-Match (tratados pelo `send` do Express). */
export function enviarArquivo(
  res: Response,
  arquivo: { absoluto: string; nome: string; etag: string; mtime: Date; tamanho: number },
  abrirNoNavegador = false,
): Promise<void> {
  const tipo = tipoSeguro(arquivo.nome);
  const inline = abrirNoNavegador && tipo !== null;
  cabecalhosSeguros(res);
  res.setHeader('Content-Type', tipo ?? 'application/octet-stream');
  res.setHeader('Content-Disposition', disposicao(inline ? 'inline' : 'attachment', arquivo.nome));
  res.setHeader('ETag', `"${arquivo.etag}"`);
  res.setHeader('Last-Modified', arquivo.mtime.toUTCString());
  // Guardar é permitido, mas sempre conferindo se a pessoa ainda tem acesso.
  res.setHeader('Cache-Control', 'private, no-cache');
  return new Promise((ok, falha) => {
    res.sendFile(
      arquivo.absoluto,
      { dotfiles: 'allow', etag: false, lastModified: false, cacheControl: false },
      (e) => {
        // Quem baixa pode desistir no meio: não é erro do servidor.
        const erro = e as (NodeJS.ErrnoException & { status?: number }) | undefined;
        if (!erro || ['ECONNABORTED', 'EPIPE', 'ECONNRESET'].includes(erro.code ?? '')) return ok();
        if (erro.status === 416) {
          res.setHeader('Content-Range', `bytes */${arquivo.tamanho}`);
          return falha(new ErroApp(416, 'faixa_invalida', 'O trecho pedido não existe'));
        }
        if (erro.status === 404) {
          return falha(new ErroApp(404, 'fora_de_sincronia', 'O arquivo não está mais no disco'));
        }
        falha(erro);
      },
    );
  });
}
