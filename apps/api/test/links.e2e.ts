import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { afterAll, beforeAll, describe, expect, it, jest } from '@jest/globals';
import request from 'supertest';
import { Usuario } from '../src/banco/entidades.js';
import { DiscoService } from '../src/arquivos/disco.service.js';
import { criarAppDeTeste, type AppDeTeste } from './apoio/app.js';
import { nuvem, type Nuvem } from './apoio/nuvem.js';

let t: AppDeTeste;
let a: Nuvem;
let b: Nuvem;
beforeAll(async () => {
  t = await criarAppDeTeste({ LINKS_URL: 'https://nuvem.exemplo.ts.net:8443/' });
  a = await nuvem(t, (await t.entrar('ana@exemplo.com')).cliente);
  b = await nuvem(t, (await t.entrar('beto@exemplo.com')).cliente);
});
afterAll(() => t?.fechar());

const criar = async (id: string, corpo: object = {}) => {
  const r = await a.cliente.post(`/api/v1/itens/${id}/links`).send(corpo);
  expect(r.status).toBe(201);
  const url = r.body.url as string;
  return { id: r.body.id as string, url, caminho: new URL(url).pathname };
};
const fora = () => request(t.http);
const ativos = async () => (await fora().get('/internal/links/ativos')).body.ativos;

describe('links temporários', () => {
  it('sem conta, baixa o arquivo; o servidor não guarda o token', async () => {
    const id = await a.arquivo('proposta & cia.txt', 'conteúdo');
    const link = await criar(id);
    expect(link.url).toMatch(/^https:\/\/nuvem\.exemplo\.ts\.net:8443\/s\/[\w-]{22}$/);

    const p = await fora().get(link.caminho);
    expect(p.status).toBe(200);
    expect(p.text).toContain('proposta &amp; cia.txt');
    expect(p.get('Content-Security-Policy')).toContain("default-src 'none'");
    const d = await fora().get(`${link.caminho}/baixar`).buffer(true);
    expect([d.status, d.text]).toEqual([200, 'conteúdo']);
    await fora().get(`${link.caminho}/baixar`).set('Range', 'bytes=3-');

    const [meu] = (await a.cliente.get('/api/v1/links')).body;
    expect(meu).toMatchObject({ nome: 'proposta & cia.txt', downloads: 1, comSenha: false });
    expect(JSON.stringify(meu)).not.toContain(link.caminho.slice(3));
    const linhas = await t.banco.query('SELECT * FROM share_links');
    expect(JSON.stringify(linhas)).not.toContain(link.caminho.slice(3));
  });

  it('vale 24 h por padrão e no máximo 7 dias', async () => {
    const id = await a.arquivo('prazo.txt', 'x');
    const r = await a.cliente.post(`/api/v1/itens/${id}/links`).send({});
    const horas = (Date.parse(r.body.expiraEm) - Date.now()) / 3_600_000;
    expect(horas).toBeCloseTo(24, 1);
    const longo = await a.cliente.post(`/api/v1/itens/${id}/links`).send({ horas: 169 });
    expect([longo.status, longo.body.code]).toEqual([400, 'prazo_longo']);
  });

  it('vencido dá 410; revogado, excluído ou de quem saiu dá 404', async () => {
    const id = await a.arquivo('some.txt', 'x');
    const [vencido, revogado, excluido] = [await criar(id), await criar(id), await criar(id)];
    await t.banco.query(
      `UPDATE share_links SET expira_em = now() - interval '1 second' WHERE id = $1`,
      [vencido.id],
    );
    for (const c of [vencido.caminho, `${vencido.caminho}/baixar`]) {
      expect((await fora().get(c)).status).toBe(410);
    }
    expect((await b.cliente.delete(`/api/v1/links/${revogado.id}`)).status).toBe(404);
    expect((await a.cliente.delete(`/api/v1/links/${revogado.id}`)).status).toBe(204);
    expect((await fora().get(`${revogado.caminho}/baixar`)).status).toBe(404);

    const usuarios = t.banco.getRepository(Usuario);
    await usuarios.update({ email: 'ana@exemplo.com' }, { ativo: false });
    expect((await fora().get(excluido.caminho)).status).toBe(404);
    await usuarios.update({ email: 'ana@exemplo.com' }, { ativo: true });
    expect((await fora().get(excluido.caminho)).status).toBe(200);

    await a.cliente.delete(`/api/v1/itens/${id}`);
    expect((await fora().get(excluido.caminho)).status).toBe(404);
    // Restaurar o arquivo não reabre o link.
    const [item] = (await a.cliente.get('/api/v1/lixeira')).body;
    await a.cliente.post(`/api/v1/lixeira/${item.id}/restaurar`);
    expect((await fora().get(excluido.caminho)).status).toBe(404);
    expect((await fora().get('/s/inventado')).status).toBe(404);
  });

  it('passar o item para outro espaço revoga o link', async () => {
    const p = await a.pasta('Vai');
    const link = await criar(await a.arquivo('v.txt', 'x', p));
    await a.cliente
      .patch(`/api/v1/itens/${p}`)
      .send({ local: { espacoId: a.pessoal, pastaId: null } });
    expect((await fora().get(link.caminho)).status).toBe(404);
  });

  it('com senha, esconde até o nome e só baixa depois dela', async () => {
    const id = await a.arquivo('sigiloso.txt', 'segredo');
    const link = await criar(id, { senha: 'abre-te' });
    const p = await fora().get(link.caminho);
    expect(p.text).not.toContain('sigiloso');
    expect((await fora().get(`${link.caminho}/baixar`)).status).toBe(303);

    const enviar = (senha: string) =>
      fora().post(`${link.caminho}/senha`).type('form').send({ senha });
    expect((await enviar('errada')).status).toBe(401);
    const certo = await enviar('abre-te');
    expect(certo.status).toBe(303);
    const cookie = certo.get('Set-Cookie')![0]!;
    for (const x of ['HttpOnly', 'Secure', `Path=${link.caminho}`]) expect(cookie).toContain(x);
    const d = await fora().get(`${link.caminho}/baixar`).set('Cookie', cookie).buffer(true);
    expect(d.text).toBe('segredo');

    // O passe de um link não serve em outro.
    const outro = await criar(id, { senha: 'abre-te' });
    expect((await fora().get(`${outro.caminho}/baixar`).set('Cookie', cookie)).status).toBe(303);

    for (let i = 0; i < 5; i++) expect((await enviar(`e${i}`)).status).toBe(401);
    expect((await enviar('abre-te')).status).toBe(429);
    // Quem errou bloqueia só a si mesmo.
    const deOutroLugar = fora().post(`${link.caminho}/senha`).type('form');
    const r = await deOutroLugar.set('X-Forwarded-For', '203.0.113.9').send({ senha: 'abre-te' });
    expect(r.status).toBe(303);
  });

  it('HEAD de uma pasta não lê os arquivos', async () => {
    const p = await a.pasta('Pesada');
    await a.arquivo('g.bin', 'x'.repeat(1000), p);
    const { caminho } = await criar(p);
    const disco = jest.spyOn(t.app.get(DiscoService), 'conferirSemLinks');
    expect((await fora().head(`${caminho}/baixar`)).status).toBe(200);
    expect(disco).not.toHaveBeenCalled();
    disco.mockRestore();
  });

  it('uma pasta baixa como zip íntegro', async () => {
    const p = await a.pasta('Entrega');
    const s = await a.pasta('Ação', p);
    await a.pasta('Vazia', p);
    for (let i = 0; i < 30; i++) await a.arquivo(`f${i}.txt`, `n${i}`, s);
    const link = await criar(p);
    const r = await fora()
      .get(`${link.caminho}/baixar`)
      .buffer(true)
      .parse((res, fim) => {
        const partes: Buffer[] = [];
        res.on('data', (c: Buffer) => partes.push(c));
        res.on('end', () => fim(null, Buffer.concat(partes)));
      });
    expect(r.get('Content-Disposition')).toContain('Entrega.zip');
    const zip = join(t.dados, 'saida.zip');
    writeFileSync(zip, r.body as Buffer);
    expect(execFileSync('unzip', ['-t', zip]).toString()).toContain('No errors');
    expect(execFileSync('unzip', ['-p', zip, '*f29.txt']).toString()).toBe('n29');
  });

  it('um dispositivo com senha de app não cria links', async () => {
    const id = await a.arquivo('dispositivo.txt', 'x');
    const { usuario, senha } = (
      await a.cliente.post('/api/v1/auth/senhas-app').send({ nome: 'PC' })
    ).body;
    const r = await fora()
      .post(`/api/v1/itens/${id}/links`)
      .auth(usuario, senha)
      .set('X-Conceito-CSRF', '1')
      .send({});
    expect(r.status).toBe(403);
  });

  it('o funil só fica sabendo se há link ativo, e só pela rede interna', async () => {
    for (const l of (await a.cliente.get('/api/v1/links')).body) {
      await a.cliente.delete(`/api/v1/links/${l.id}`);
    }
    expect(await ativos()).toBe(false);
    const link = await criar(await a.arquivo('ativo.txt', 'x'));
    expect(await ativos()).toBe(true);
    await a.cliente.delete(`/api/v1/links/${link.id}`);
    expect(await ativos()).toBe(false);
    const r = await fora().get('/internal/links/ativos').set('X-Forwarded-For', '1.2.3.4');
    expect(r.status).toBe(404);
  });
});
