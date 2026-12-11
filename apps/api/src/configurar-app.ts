import type { NestExpressApplication } from '@nestjs/platform-express';
import { Logger } from 'nestjs-pino';

/** Configuração comum ao servidor real e aos testes. */
export function configurarApp(app: NestExpressApplication): void {
  app.useLogger(app.get(Logger));
  app.setGlobalPrefix('api/v1', { exclude: ['health'] });
  app.disable('x-powered-by');
  app.enableShutdownHooks();
}
