import 'reflect-metadata';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { NestExpressApplication } from '@nestjs/platform-express';
import { Test } from '@nestjs/testing';
import { criarBancoDeTeste } from './banco.js';

/** Sobe a aplicação inteira com banco e DATA_DIR próprios. */
export async function criarAppDeTeste(env: Record<string, string> = {}) {
  const banco = await criarBancoDeTeste();
  const dados = await mkdtemp(join(tmpdir(), 'conceito-'));
  Object.assign(process.env, { NODE_ENV: 'test', LOG_LEVEL: 'silent', DATA_DIR: dados });
  for (const [k, v] of Object.entries({ ...banco.env, ...env })) process.env[k] = String(v);

  // Importação tardia: o ConfigModule valida o ambiente ao carregar o módulo.
  const { AppModule } = await import('../../src/app.module.js');
  const { configurarApp } = await import('../../src/configurar-app.js');
  const modulo = await Test.createTestingModule({ imports: [AppModule] }).compile();
  const app = modulo.createNestApplication<NestExpressApplication>({ bufferLogs: true });
  configurarApp(app);
  await app.init();
  return {
    app,
    dados,
    http: app.getHttpServer(),
    async fechar() {
      await app.close();
      await banco.apagar();
      await rm(dados, { recursive: true, force: true });
    },
  };
}
