import 'reflect-metadata';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { NestExpressApplication } from '@nestjs/platform-express';
import { Test } from '@nestjs/testing';
import request from 'supertest';
import { DataSource } from 'typeorm';
import { SessoesService, COOKIE_SESSAO } from '../../src/acesso/sessoes.service.js';
import { UsuariosService } from '../../src/acesso/usuarios.service.js';
import { VerificadorDeToken } from '../../src/acesso/verificador-firebase.js';
import { AppModule } from '../../src/app.module.js';
import type { Papel } from '../../src/banco/entidades.js';
import { validarAmbiente } from '../../src/config/ambiente.js';
import { AMBIENTE } from '../../src/config/configuracao.module.js';
import { configurarApp } from '../../src/configurar-app.js';
import { criarBancoDeTeste } from './banco.js';
import { VerificadorFalso } from './verificador-falso.js';

/** Sobe a aplicação inteira com banco e DATA_DIR próprios e o Google simulado. */
export async function criarAppDeTeste(env: Record<string, unknown> = {}) {
  const banco = await criarBancoDeTeste();
  const dados = await mkdtemp(join(tmpdir(), 'conceito-'));
  const google = new VerificadorFalso();
  const modulo = await Test.createTestingModule({ imports: [AppModule] })
    .overrideProvider(AMBIENTE)
    .useValue(
      validarAmbiente({
        NODE_ENV: 'test',
        LOG_LEVEL: 'silent',
        DATA_DIR: dados,
        ...banco.env,
        ...env,
      }),
    )
    .overrideProvider(VerificadorDeToken)
    .useValue(google)
    .compile();
  const app = modulo.createNestApplication<NestExpressApplication>({ bufferLogs: true });
  configurarApp(app);
  await app.init();
  // Uma porta só para o arquivo inteiro: o supertest não abre uma por requisição.
  await app.listen(0, '127.0.0.1');
  const http = app.getHttpServer();

  return {
    app,
    dados,
    google,
    http,
    banco: app.get(DataSource),
    /** Cria um usuário já logado e devolve um cliente com cookie e cabeçalho anti-CSRF. */
    async entrar(email: string, papel: Papel = 'membro') {
      const usuario = await app.get(UsuariosService).criar({ email, nome: email, papel });
      const token = await app.get(SessoesService).criar(usuario, {});
      const cookie = `${COOKIE_SESSAO}=${token}`;
      const cliente = request.agent(http).set('Cookie', cookie).set('X-Conceito-CSRF', '1');
      return { usuario, cookie, cliente };
    },
    async fechar() {
      await app.close();
      await banco.apagar();
      await rm(dados, { recursive: true, force: true });
    },
  };
}
export type AppDeTeste = Awaited<ReturnType<typeof criarAppDeTeste>>;
