import { request as pedir, type IncomingHttpHeaders } from 'node:http';
import type { AddressInfo } from 'node:net';
import { text } from 'node:stream/consumers';
import { afterAll, beforeAll, describe, expect, it } from '@jest/globals';
import { xmlValido } from './apoio/xml.js';
import { criarAppDeTeste, type AppDeTeste } from './apoio/app.js';
import { nuvem, type Nuvem } from './apoio/nuvem.js';

let t: AppDeTeste;
let a: Nuvem;
let b: Nuvem;
let porta: number;
const senhas: Record<string, string> = {};

interface Resposta {
  status: number;
  texto: string;
  h: IncomingHttpHeaders;
}
/** O supertest não conhece PROPFIND e companhia: fala HTTP direto. */
function dav(
  metodo: string,
  caminho: string,
  { corpo, como = 'ana', ...h }: { corpo?: string; como?: string } & Record<string, string> = {},
): Promise<Resposta> {
  const auth = como
    ? { Authorization: `Basic ${Buffer.from(senhas[como]!).toString('base64')}` }
    : {};
  return new Promise((ok, falha) => {
    const req = pedir(
      {
        port: porta,
        method: metodo,
        path: encodeURI(`/dav${caminho}`),
        headers: { ...auth, ...h, 'Content-Length': Buffer.byteLength(corpo ?? '') },
      },
      (res) => {
        text(res).then((texto) => ok({ status: res.statusCode!, texto, h: res.headers }), falha);
      },
    );
    req.on('error', falha);
    req.end(corpo);
  });
}
const hrefs = (r: Resposta) =>
  [...r.texto.matchAll(/<D:response><D:href>([^<]*)/g)].map((m) => decodeURI(m[1]!));

beforeAll(async () => {
  t = await criarAppDeTeste();
  porta = (t.http.address() as AddressInfo).port;
  for (const nome of ['ana', 'beto']) {
    const { cliente } = await t.entrar(`${nome}@exemplo.com`);
    const { usuario, senha } = (await cliente.post('/api/v1/auth/senhas-app').send({ nome: 'PC' }))
      .body;
    senhas[nome] = `${usuario}:${senha}`;
    const n = await nuvem(t, cliente);
    if (nome === 'ana') a = n;
    else b = n;
  }
});
afterAll(() => t?.fechar());

describe('acesso', () => {
  it('pede senha de app e não aceita o cookie da web', async () => {
    const r = await dav('PROPFIND', '/', { como: '' });
    expect([r.status, r.h['www-authenticate']]).toEqual([401, expect.stringMatching(/^Basic/)]);
    const { cookie } = await t.entrar('cookie@exemplo.com');
    expect((await dav('PUT', '/Empresa/x.txt', { como: '', Cookie: cookie })).status).toBe(401);
  });

  it('cada um só alcança o próprio espaço pessoal', async () => {
    await a.pasta('Diário', null, a.pessoal);
    expect(hrefs(await dav('PROPFIND', '/Pessoal', { Depth: '1' }))).toContain(
      '/dav/Pessoal/Diário/',
    );
    expect((await dav('PROPFIND', '/Pessoal/Diário', { como: 'beto', Depth: '0' })).status).toBe(
      404,
    );
    expect(b.pessoal).not.toBe(a.pessoal);
  });

  it.each(['/Empresa/../Pessoal', '/Empresa/%2e%2e/x', '/Empresa/a%2fb', '/Empresa/%ff'])(
    'recusa o endereço %s',
    async (caminho) => {
      const r = await new Promise<number>((ok) =>
        pedir(
          {
            port: porta,
            method: 'PROPFIND',
            path: `/dav${caminho}`,
            headers: { Authorization: `Basic ${Buffer.from(senhas.ana!).toString('base64')}` },
          },
          (res) => {
            res.resume();
            ok(res.statusCode!);
          },
        ).end(),
      );
      expect(r).toBe(400);
    },
  );
});

describe('leitura', () => {
  it('OPTIONS anuncia as classes 1 e 2', async () => {
    const r = await dav('OPTIONS', '/');
    expect([r.status, r.h.dav, r.h['ms-author-via']]).toEqual([200, '1, 2', 'DAV']);
  });

  it('PROPFIND lista com XML válido, mesmo com nomes difíceis', async () => {
    const p = await a.pasta('R&D 100% #1');
    await a.arquivo("d'água & ção.txt", 'oi!', p);
    expect(hrefs(await dav('PROPFIND', '/', { Depth: '1' }))).toEqual([
      '/dav/',
      '/dav/Empresa/',
      '/dav/Pessoal/',
    ]);
    const raiz = await dav('PROPFIND', '/Empresa', { Depth: '1' });
    expect(raiz.status).toBe(207);
    expect(xmlValido(raiz.texto)).toBe(true);
    const href = /<D:href>(\/dav\/Empresa\/R%26D[^<]*)<\/D:href>/.exec(raiz.texto)![1]!;
    expect(href).toBe('/dav/Empresa/R%26D%20100%25%20%231/');

    const dentro = await new Promise<string>((ok) =>
      pedir(
        {
          port: porta,
          method: 'PROPFIND',
          path: href,
          headers: {
            Authorization: `Basic ${Buffer.from(senhas.ana!).toString('base64')}`,
            Depth: '1',
          },
        },
        (res) => void text(res).then(ok),
      ).end(),
    );
    expect(xmlValido(dentro)).toBe(true);
    expect(dentro).toContain("<D:displayname>d'água &amp; ção.txt</D:displayname>");
    expect(dentro).toContain('<D:getcontentlength>3</D:getcontentlength>');
  });

  it('Depth 0 traz só o item; infinity é recusado; ausente dá 404', async () => {
    expect(hrefs(await dav('PROPFIND', '/Empresa', { Depth: '0' }))).toEqual(['/dav/Empresa/']);
    expect((await dav('PROPFIND', '/Empresa', { Depth: 'infinity' })).status).toBe(403);
    expect((await dav('PROPFIND', '/Empresa/nada', { Depth: '0' })).status).toBe(404);
    expect((await dav('PROPFIND', '/Outro', { Depth: '0' })).status).toBe(404);
  });

  it('GET com Range e HEAD', async () => {
    await a.arquivo('ler.txt', '0123456789');
    const r = await dav('GET', '/Empresa/ler.txt', { Range: 'bytes=3-5' });
    expect([r.status, r.texto]).toEqual([206, '345']);
    const h = await dav('HEAD', '/Empresa/ler.txt');
    expect([h.status, h.h['content-length'], h.texto]).toEqual([200, '10', '']);
    expect((await dav('GET', '/Empresa')).status).toBe(405);
  });
});

describe('escrita', () => {
  it('PUT cria, sobrescreve guardando versão e respeita as condições', async () => {
    const c = await dav('PUT', '/Empresa/put.txt', { corpo: 'um', 'X-OC-Mtime': '1700000000' });
    expect([c.status, c.h['x-oc-mtime']]).toEqual([201, 'accepted']);
    expect((await dav('PUT', '/empresa/PUT.txt', { corpo: 'dois' })).status).toBe(204);
    expect(await a.lerDisco('put.txt')).toBe('dois');
    const item = (await a.listar()).find((i) => i.nome === 'put.txt')!;
    const versoes = (await a.cliente.get(`/api/v1/itens/${item.id}/versoes`)).body;
    expect(versoes).toMatchObject([{ tamanho: 2, mtime: '2023-11-14T22:13:20.000Z' }]);

    const nova = { corpo: 'x', 'If-None-Match': '*' };
    expect((await dav('PUT', '/Empresa/put.txt', nova)).status).toBe(412);
    const velha = { corpo: 'x', 'If-Match': c.h.etag! };
    expect((await dav('PUT', '/Empresa/put.txt', velha)).status).toBe(412);
  });

  it('um arquivo criado vazio e depois preenchido não deixa versão vazia', async () => {
    await dav('PUT', '/Empresa/finder.txt', { corpo: '' });
    expect((await dav('PUT', '/Empresa/finder.txt', { corpo: 'cheio' })).status).toBe(204);
    const item = (await a.listar()).find((i) => i.nome === 'finder.txt')!;
    expect((await a.cliente.get(`/api/v1/itens/${item.id}/versoes`)).body).toEqual([]);
    // E a troca seguinte, que reaproveita o número da versão, funciona.
    expect((await dav('PUT', '/Empresa/finder.txt', { corpo: 'outro' })).status).toBe(204);
  });

  it('um envio interrompido não grava nada', async () => {
    await dav('PUT', '/Empresa/cortado.txt', { corpo: 'inteiro' });
    await new Promise<void>((ok) => {
      const req = pedir({
        port: porta,
        method: 'PUT',
        path: '/dav/Empresa/cortado.txt',
        headers: {
          Authorization: `Basic ${Buffer.from(senhas.ana!).toString('base64')}`,
          'Content-Length': 1000,
        },
      });
      req.on('error', () => ok());
      req.write('pedaço');
      setTimeout(() => req.destroy(), 100);
    });
    await new Promise((ok) => setTimeout(ok, 200));
    expect(await a.lerDisco('cortado.txt')).toBe('inteiro');
  });

  it('recusa pasta inexistente, nome inválido e as pastas fixas', async () => {
    expect((await dav('PUT', '/Empresa/nao/ha.txt', { corpo: 'x' })).status).toBe(409);
    expect((await dav('PUT', '/Empresa/CON', { corpo: 'x' })).status).toBe(400);
    expect((await dav('PUT', '/Empresa', { corpo: 'x' })).status).toBe(403);
    expect((await dav('DELETE', '/Empresa')).status).toBe(403);
    expect((await dav('DELETE', '/Pessoal')).status).toBe(403);
    expect((await dav('MKCOL', '/Nova')).status).toBe(404);
  });

  it('MKCOL', async () => {
    expect((await dav('MKCOL', '/Empresa/Col')).status).toBe(201);
    expect((await dav('MKCOL', '/Empresa/Col')).status).toBe(405);
    expect((await dav('MKCOL', '/Empresa/x/y')).status).toBe(409);
    expect((await dav('MKCOL', '/Empresa/Corpo', { corpo: '<x/>' })).status).toBe(415);
  });

  it('DELETE manda para a lixeira', async () => {
    await dav('PUT', '/Empresa/apagar.txt', { corpo: 'x' });
    expect((await dav('DELETE', '/Empresa/apagar.txt')).status).toBe(204);
    expect((await dav('DELETE', '/Empresa/apagar.txt')).status).toBe(404);
    const lixeira = (await a.cliente.get('/api/v1/lixeira')).body;
    expect(lixeira).toContainEqual(expect.objectContaining({ caminhoOriginal: 'apagar.txt' }));
  });

  const para = (c: string) => `http://qualquer:1/dav${encodeURI(c)}`;

  it('MOVE renomeia, e o destino substituído vai para a lixeira', async () => {
    await dav('PUT', '/Empresa/novo.docx', { corpo: 'novo' });
    await dav('PUT', '/Empresa/velho.docx', { corpo: 'velho' });
    const d = { Destination: para('/Empresa/velho.docx') };
    expect((await dav('MOVE', '/Empresa/novo.docx', { ...d, Overwrite: 'F' })).status).toBe(412);
    expect((await dav('MOVE', '/Empresa/novo.docx', d)).status).toBe(204);
    expect(await a.lerDisco('velho.docx')).toBe('novo');
    const lixeira = (await a.cliente.get('/api/v1/lixeira')).body;
    expect(lixeira).toContainEqual(expect.objectContaining({ caminhoOriginal: 'velho.docx' }));
    const caixa = { Destination: para('/Empresa/VELHO.docx') };
    expect((await dav('MOVE', '/Empresa/velho.docx', caixa)).status).toBe(204);
    expect(await a.lerDisco('VELHO.docx')).toBe('novo');
  });

  it('COPY copia pastas e recusa destinos sem sentido', async () => {
    await dav('MKCOL', '/Empresa/Fonte');
    await dav('PUT', '/Empresa/Fonte/a.txt', { corpo: 'a' });
    const copiar = (d: string, extra = {}) =>
      dav('COPY', '/Empresa/Fonte', { Destination: para(d), ...extra });
    expect((await copiar('/Empresa/Copia')).status).toBe(201);
    expect(await a.lerDisco('Copia', 'a.txt')).toBe('a');
    expect((await copiar('/Empresa/Rasa', { Depth: '0' })).status).toBe(201);
    expect(hrefs(await dav('PROPFIND', '/Empresa/Rasa', { Depth: '1' }))).toHaveLength(1);
    expect((await copiar('/Empresa/Fonte/Dentro')).status).toBe(403);
    expect((await copiar('/Empresa/nao/ha')).status).toBe(409);
    const fora = await dav('COPY', '/Empresa/Fonte', { Destination: 'http://x/outro' });
    expect(fora.status).toBe(502);
    // Mover um filho por cima do próprio pai apagaria os dois.
    const d = { Destination: para('/Empresa/Fonte') };
    expect((await dav('MOVE', '/Empresa/Fonte/a.txt', d)).status).toBe(403);
    expect(await a.lerDisco('Fonte', 'a.txt')).toBe('a');
  });

  it('PROPPATCH guarda a data que o Windows manda', async () => {
    await dav('PUT', '/Empresa/data.txt', { corpo: 'x' });
    const r = await dav('PROPPATCH', '/Empresa/data.txt', {
      corpo: `<?xml version="1.0"?><D:propertyupdate xmlns:D="DAV:" xmlns:Z="urn:schemas-microsoft-com:">
        <D:set><D:prop><Z:Win32LastModifiedTime>Tue, 14 Nov 2023 22:13:20 GMT</Z:Win32LastModifiedTime>
        <Z:Win32FileAttributes>00000020</Z:Win32FileAttributes></D:prop></D:set></D:propertyupdate>`,
    });
    expect(r.status).toBe(207);
    expect(xmlValido(r.texto)).toBe(true);
    expect(r.texto).not.toContain('403');
    const item = (await a.listar()).find((i) => i.nome === 'data.txt')!;
    expect(item.mtime).toBe('2023-11-14T22:13:20.000Z');
  });
});

describe('bloqueios', () => {
  const LOCK = `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope>
    <D:locktype><D:write/></D:locktype><D:owner>PC da Ana</D:owner></D:lockinfo>`;

  it('quem não tem o token não grava, move nem apaga; com ele, sim', async () => {
    await dav('MKCOL', '/Empresa/Trava');
    await dav('PUT', '/Empresa/Trava/doc.txt', { corpo: '1' });
    const arq = '/Empresa/Trava/doc.txt';
    const l = await dav('LOCK', arq, { corpo: LOCK, Timeout: 'Second-600' });
    expect(l.status).toBe(200);
    expect(xmlValido(l.texto)).toBe(true);
    const token = l.h['lock-token'] as string;

    expect((await dav('PUT', arq, { corpo: '2', como: 'beto' })).status).toBe(423);
    expect((await dav('PUT', arq, { corpo: '2' })).status).toBe(423);
    expect((await dav('DELETE', '/Empresa/Trava', { como: 'beto' })).status).toBe(423);
    expect((await dav('LOCK', arq, { corpo: LOCK, como: 'beto' })).status).toBe(423);
    // Saber o token não basta: o bloqueio é da pessoa.
    const If = `(${token})`;
    expect((await dav('PUT', arq, { corpo: '2', como: 'beto', If })).status).toBe(423);
    expect((await dav('PUT', arq, { corpo: '2', If })).status).toBe(204);

    expect((await dav('LOCK', arq, { If })).status).toBe(200);
    expect((await dav('UNLOCK', arq, { 'Lock-Token': token, como: 'beto' })).status).toBe(409);
    expect((await dav('UNLOCK', arq, { 'Lock-Token': token })).status).toBe(204);
    expect((await dav('PUT', arq, { corpo: '3', como: 'beto' })).status).toBe(204);
  });

  it('bloquear um arquivo que não existe reserva o nome sem criá-lo', async () => {
    const l = await dav('LOCK', '/Empresa/futuro.txt', { corpo: LOCK });
    expect(l.status).toBe(201);
    expect((await dav('PUT', '/Empresa/futuro.txt', { corpo: 'x', como: 'beto' })).status).toBe(
      423,
    );
    expect((await dav('PROPFIND', '/Empresa/futuro.txt', { Depth: '0' })).status).toBe(404);
    const If = `(${l.h['lock-token'] as string})`;
    expect((await dav('PUT', '/Empresa/futuro.txt', { corpo: 'x', If })).status).toBe(201);
  });
});
