import type { NestExpressApplication } from '@nestjs/platform-express';
import { EnvioTusService, ROTA_ENVIOS } from './arquivos/envio-tus.service.js';
import cookieParser from 'cookie-parser';
import { Logger } from 'nestjs-pino';

/** Configuração comum ao servidor real e aos testes. */
export function configurarApp(app: NestExpressApplication): void {
  app.useLogger(app.get(Logger));
  app.setGlobalPrefix('api/v1', { exclude: ['health'] });
  app.disable('x-powered-by');
  // Só o nginx e o Tailscale, na rede interna do compose, podem informar o IP do cliente.
  app.set('trust proxy', ['loopback', 'linklocal', 'uniquelocal']);
  app.use(cookieParser());
  app.use(ROTA_ENVIOS, app.get(EnvioTusService).middleware);
  app.enableShutdownHooks();
}
