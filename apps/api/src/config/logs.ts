import type { IncomingMessage } from 'node:http';
import type { Params } from 'nestjs-pino';
import type { Ambiente } from './ambiente.js';

/** O token do link é uma credencial: quem lê o log não pode conseguir abrir o link. */
export function urlSemSegredos(url: string): string {
  return url.replace(/^\/s\/[^/?#]+/, '/s/***').replace(/\?.*$/, '');
}

export function opcoesDeLog(nivel: Ambiente['LOG_LEVEL']): Params {
  return {
    pinoHttp: {
      level: nivel,
      // Só o necessário: cabeçalhos (cookie, authorization) nunca entram no log.
      serializers: {
        req: (req: IncomingMessage & { id?: unknown }) => ({
          id: req.id,
          method: req.method,
          url: urlSemSegredos(req.url ?? ''),
        }),
        res: (res: { statusCode: number }) => ({ statusCode: res.statusCode }),
      },
      autoLogging: { ignore: (req) => req.url === '/health' },
    },
  };
}
