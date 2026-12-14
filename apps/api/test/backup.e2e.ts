import { mkdtemp, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterAll, beforeAll, expect, it } from '@jest/globals';
import request from 'supertest';
import { criarAppDeTeste, type AppDeTeste } from './apoio/app.js';

let t: AppDeTeste;
let estado: string;
let cliente: Awaited<ReturnType<AppDeTeste['entrar']>>['cliente'];
const anotar = (nome: string, valor: string | number) =>
  writeFile(join(estado, nome), `${valor}\n`);
const situacao = async () => (await cliente.get('/api/v1/backup').expect(200)).body;
const segundos = (horasAtras: number) => Math.floor(Date.now() / 1000) - horasAtras * 3600;

beforeAll(async () => {
  estado = await mkdtemp(join(tmpdir(), 'conceito-estado-'));
  t = await criarAppDeTeste({ BACKUP_ESTADO: estado, PERFIS: 'tailscale,backup' });
  ({ cliente } = await t.entrar('ana@exemplo.com'));
});
afterAll(() => t?.fechar());

it('só responde a quem entrou', async () => {
  await request(t.http).get('/api/v1/backup').expect(401);
});

it('ligado e sem nenhuma cópia não está em dia', async () => {
  expect(await situacao()).toMatchObject({ ligado: true, inicio: null, fim: null, emDia: false });
});

it('diz quando foi o último e se está em dia', async () => {
  await anotar('destino', 'sftp://ana@192.0.2.1:22/copias');
  await anotar('inicio', segundos(3));
  await anotar('backup', segundos(2));
  const r = await situacao();
  expect(r).toMatchObject({ destino: 'servidor', emDia: true, falhou: false });
  expect(Date.parse(r.fim) - Date.parse(r.inicio)).toBe(3_600_000);
  expect(JSON.stringify(r)).not.toContain('192.0.2.1');

  await anotar('backup', segundos(49));
  expect(await situacao()).toMatchObject({ emDia: false });
});

it('depois de mudar de lugar, volta a nunca', async () => {
  await anotar('destino', '/backup/conceito');
  await anotar('inicio', 0);
  await anotar('backup', 0);
  expect(await situacao()).toMatchObject({ destino: 'disco', inicio: null, emDia: false });
});

it('sem o backup ligado, uma anotação antiga não conta', async () => {
  const outro = await criarAppDeTeste({ BACKUP_ESTADO: estado });
  try {
    await anotar('inicio', segundos(1));
    await anotar('backup', segundos(1));
    const { cliente: c } = await outro.entrar('bia@exemplo.com');
    expect((await c.get('/api/v1/backup')).body).toMatchObject({ ligado: false, emDia: false });
  } finally {
    await outro.fechar();
  }
});
