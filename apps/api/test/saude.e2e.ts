import { afterAll, beforeAll, expect, it } from '@jest/globals';
import request from 'supertest';
import { criarAppDeTeste } from './apoio/app.js';

let t: Awaited<ReturnType<typeof criarAppDeTeste>>;
beforeAll(async () => {
  t = await criarAppDeTeste();
});
afterAll(() => t?.fechar());

it('GET /health responde 200 com o banco no ar', async () => {
  const r = await request(t.http).get('/health');
  expect(r.status).toBe(200);
  expect(r.body).toEqual({ status: 'ok' });
});
