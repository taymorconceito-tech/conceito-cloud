import { existsSync } from 'node:fs';
import { mkdir, readFile, rm, symlink, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { afterAll, beforeAll, describe, expect, it } from '@jest/globals';
import { criarAppDeTeste, type AppDeTeste } from './apoio/app.js';
import { nuvem, type Nuvem } from './apoio/nuvem.js';

let t: AppDeTeste;
let a: Nuvem;
let b: Nuvem;
beforeAll(async () => {
  t = await criarAppDeTeste();
  a = await nuvem(t, (await t.entrar('ana@exemplo.com')).cliente);
  b = await nuvem(t, (await t.entrar('ana@outro.com')).cliente);
});
afterAll(() => t?.fechar());

describe('espaços', () => {
  it('a empresa é de todos e o pessoal é só do dono', async () => {
    expect(a.empresa).toBe(b.empresa);
    expect(a.pessoal).not.toBe(b.pessoal);
    const segredo = await a.pasta('Segredo', null, a.pessoal);
    expect((await b.cliente.get(`/api/v1/espacos/${a.pessoal}/itens`)).status).toBe(404);
    expect((await b.cliente.get(`/api/v1/itens/${segredo}`)).status).toBe(404);
    expect((await b.cliente.delete(`/api/v1/itens/${segredo}`)).status).toBe(404);
    expect((await b.cliente.get('/api/v1/busca?q=segredo')).body).toEqual([]);
    // Nem dá para alcançar a pasta alheia pelo espaço da empresa.
    const r = await b.cliente.get(`/api/v1/espacos/${b.empresa}/itens?pasta=${segredo}`);
    expect(r.status).toBe(404);
  });

  it('pastas pessoais têm nomes legíveis e únicos no disco', async () => {
    await b.nomes(undefined, b.pessoal);
    expect(existsSync(join(t.dados, 'arquivos/pessoal/ana'))).toBe(true);
    expect(existsSync(join(t.dados, 'arquivos/pessoal/ana-2'))).toBe(true);
  });
});

describe('listar e criar', () => {
  it('pastas primeiro, em ordem alfabética do português, paginando sem repetir', async () => {
    const p = await a.pasta('Listagem');
    for (const n of ['zebra.txt', 'Ática.txt', 'banco.txt', 'abacate.txt']) {
      await a.arquivo(n, n, p);
    }
    await a.pasta('Zeta', p);
    const esperado = ['Zeta', 'abacate.txt', 'Ática.txt', 'banco.txt', 'zebra.txt'];
    expect(await a.nomes(p)).toEqual(esperado);

    const lidos: string[] = [];
    let cursor: string | null = null;
    do {
      const r = await a.cliente
        .get(`/api/v1/espacos/${a.empresa}/itens`)
        .query({ pasta: p, limite: 2, ...(cursor && { cursor }) });
      lidos.push(...r.body.itens.map((i: { nome: string }) => i.nome));
      cursor = r.body.proximo;
      expect(r.body.trilha).toEqual([{ id: p, nome: 'Listagem' }]);
    } while (cursor);
    expect(lidos).toEqual(esperado);
  });

  it('nome repetido (mesmo mudando maiúsculas) dá 409 com sugestão', async () => {
    await a.pasta('Contratos');
    const r = await a.cliente
      .post(`/api/v1/espacos/${a.empresa}/pastas`)
      .send({ nome: 'CONTRATOS' });
    expect(r.status).toBe(409);
    expect(r.body).toMatchObject({
      code: 'nome_existe',
      details: { sugestao: 'CONTRATOS (2)' },
    });
  });

  it.each(['../fora', '..', 'a/b', 'CON', 'fim.'])('recusa o nome %s', async (nome) => {
    const r = await a.cliente.post(`/api/v1/espacos/${a.empresa}/pastas`).send({ nome });
    expect(r.status).toBe(400);
    expect(r.body.code).toBe('nome_invalido');
  });

  it('busca por parte do nome sem ligar para acento', async () => {
    const p = await a.pasta('Busca');
    await a.arquivo('Relatório Anual_2026.txt', 'x', p);
    const r = await a.cliente.get('/api/v1/busca').query({ q: 'RELATORIO anual_' });
    expect(r.body).toMatchObject([{ caminho: 'Busca/Relatório Anual_2026.txt' }]);
    expect((await a.cliente.get('/api/v1/busca').query({ q: 'l%a' })).body).toEqual([]);
  });
});

describe('mover e renomear', () => {
  const mover = (id: string, c: object) => a.cliente.patch(`/api/v1/itens/${id}`).send(c);

  it('renomeia uma pasta no banco e no disco, com o conteúdo', async () => {
    const p = await a.pasta('Antes');
    const f = await a.arquivo('x.txt', 'conteúdo', p);
    expect((await mover(p, { nome: 'Depois' })).status).toBe(200);
    expect(await a.lerDisco('Depois', 'x.txt')).toBe('conteúdo');
    expect((await a.cliente.get(`/api/v1/itens/${f}/conteudo`)).status).toBe(200);
    // Só trocar maiúsculas também é renomear.
    expect((await mover(p, { nome: 'DEPOIS' })).body.nome).toBe('DEPOIS');
    expect(await a.lerDisco('DEPOIS', 'x.txt')).toBe('conteúdo');
  });

  it('recusa mover para dentro de si mesma e por cima de outro item', async () => {
    const p = await a.pasta('Pai');
    const filha = await a.pasta('Filha', p);
    for (const pastaId of [p, filha]) {
      const r = await mover(p, { local: { espacoId: a.empresa, pastaId } });
      expect([r.status, r.body.code]).toEqual([400, 'destino_invalido']);
    }
    await a.pasta('Ocupado');
    expect((await mover(p, { nome: 'ocupado' })).status).toBe(409);
    expect(await a.nomes(p)).toEqual(['Filha']);
  });

  it('leva uma pasta inteira para o espaço pessoal', async () => {
    const p = await a.pasta('Migrar');
    const f = await a.arquivo('m.txt', 'm', p);
    const antes = await a.posicao();
    expect((await mover(p, { local: { espacoId: a.pessoal, pastaId: null } })).status).toBe(200);
    expect((await b.cliente.get(`/api/v1/itens/${f}`)).status).toBe(404);
    expect((await a.cliente.get(`/api/v1/itens/${f}/conteudo`)).status).toBe(200);
    // O outro sócio só fica sabendo que a pasta saiu da empresa.
    expect((await b.mudancas(antes)).map((m) => [m.tipo, m.caminho])).toEqual([
      ['delete', 'Migrar'],
    ]);
    expect((await a.mudancas(antes)).map((m) => m.tipo)).toEqual(['delete', 'create']);
  });

  it('se o disco recusa, o banco volta atrás', async () => {
    const f = await a.arquivo('intacto.txt', 'ok');
    await writeFile(a.noDisco('estranho.txt'), 'criado por fora');
    const r = await mover(f, { nome: 'estranho.txt' });
    expect(r.status).toBe(409);
    expect((await a.cliente.get(`/api/v1/itens/${f}`)).body.nome).toBe('intacto.txt');
    expect(await a.lerDisco('estranho.txt')).toBe('criado por fora');
    await rm(a.noDisco('estranho.txt'));
  });
});

describe('copiar', () => {
  it('copia uma pasta inteira com ids novos e numera o nome', async () => {
    const p = await a.pasta('Modelo');
    const s = await a.pasta('Sub', p);
    const f = await a.arquivo('a.txt', 'original', s);
    const r = await a.cliente
      .post(`/api/v1/itens/${p}/copiar`)
      .send({ local: { espacoId: a.empresa, pastaId: null } });
    expect(r.status).toBe(201);
    expect(r.body.nome).toBe('Modelo (2)');
    expect(await a.lerDisco('Modelo (2)', 'Sub', 'a.txt')).toBe('original');
    const [sub] = await a.listar(r.body.id);
    const [copia] = await a.listar(sub!.id);
    expect(copia!.id).not.toBe(f);

    const dentro = await a.cliente
      .post(`/api/v1/itens/${p}/copiar`)
      .send({ local: { espacoId: a.empresa, pastaId: s } });
    expect(dentro.status).toBe(400);
  });
});

describe('links simbólicos', () => {
  it('não lê nem grava através de um link colocado no disco', async () => {
    const fora = join(t.dados, 'fora');
    await mkdir(fora);
    await writeFile(join(fora, 'segredo.txt'), 'segredo');
    const p = await a.pasta('Trocada');
    const f = await a.arquivo('segredo.txt', 'normal', p);
    await rm(a.noDisco('Trocada'), { recursive: true });
    await symlink(fora, a.noDisco('Trocada'));

    expect((await a.cliente.get(`/api/v1/itens/${f}/conteudo`)).status).toBe(400);
    expect((await a.enviar('novo.txt', 'x', { pastaId: p })).status).toBe(400);
    expect((await a.enviar('segredo.txt', 'x', { pastaId: p })).status).toBe(400);
    expect(await readFile(join(fora, 'segredo.txt'), 'utf8')).toBe('segredo');
    expect(existsSync(join(fora, 'novo.txt'))).toBe(false);
    await rm(a.noDisco('Trocada'));
  });
});

it('operações simultâneas não deixam banco e disco diferentes', async () => {
  const p = await a.pasta('Disputa');
  const rs = await Promise.all(
    Array.from({ length: 20 }, (_, i) => a.enviar('mesmo.txt', `v${i}`, { pastaId: p })),
  );
  expect(rs.every((r) => r.status === 201)).toBe(true);
  const [item] = await a.listar(p);
  const conteudo = await a.cliente.get(`/api/v1/itens/${item!.id}/conteudo`).buffer(true);
  expect(conteudo.text).toBe(await a.lerDisco('Disputa', 'mesmo.txt'));
  const versoes = (await a.cliente.get(`/api/v1/itens/${item!.id}/versoes`)).body;
  expect(versoes).toHaveLength(19);
});
