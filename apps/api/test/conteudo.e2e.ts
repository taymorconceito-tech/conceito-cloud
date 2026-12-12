import { existsSync } from 'node:fs';
import { mkdir, readdir, readFile, rename, stat, utimes, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { afterAll, beforeAll, describe, expect, it, jest } from '@jest/globals';
import request from 'supertest';
import { DiscoService } from '../src/arquivos/disco.service.js';
import { EnvioTusService } from '../src/arquivos/envio-tus.service.js';
import { LimpezaService } from '../src/arquivos/limpeza.service.js';
import { criarAppDeTeste, type AppDeTeste } from './apoio/app.js';
import { meta, nuvem, type Nuvem } from './apoio/nuvem.js';

let t: AppDeTeste;
let a: Nuvem;
let b: Nuvem;
beforeAll(async () => {
  t = await criarAppDeTeste();
  a = await nuvem(t, (await t.entrar('ana@exemplo.com')).cliente);
  b = await nuvem(t, (await t.entrar('beto@exemplo.com')).cliente);
});
afterAll(() => t?.fechar());

const texto = async (url: string) => (await a.cliente.get(url).buffer(true)).text;
const versoes = async (id: string) =>
  (await a.cliente.get(`/api/v1/itens/${id}/versoes`)).body as { id: string; numero: number }[];
const temporarios = async () => [
  ...(await readdir(join(t.dados, '.tmp'))).filter((n) => n !== 'tus'),
  ...(await readdir(join(t.dados, '.tmp/tus'))),
];

describe('gravar e versões', () => {
  it('sobrescrever guarda a versão anterior, e restaurar guarda a atual', async () => {
    const id = await a.arquivo('plano.txt', 'primeira');
    expect((await a.enviar('PLANO.txt', 'segunda')).get('X-Conceito-Item')).toBe(id);
    expect(await a.lerDisco('plano.txt')).toBe('segunda');
    const [v1] = await versoes(id);
    expect(await texto(`/api/v1/itens/${id}/versoes/${v1!.id}/conteudo`)).toBe('primeira');

    const r = await a.cliente.post(`/api/v1/itens/${id}/versoes/${v1!.id}/restaurar`);
    expect(r.status).toBe(200);
    expect(await a.lerDisco('plano.txt')).toBe('primeira');
    const depois = await versoes(id);
    expect(depois.map((v) => v.numero)).toEqual([2, 1]);
    expect(await texto(`/api/v1/itens/${id}/versoes/${depois[0]!.id}/conteudo`)).toBe('segunda');
  });

  it('enviar o mesmo conteúdo não cria versão nem mudança', async () => {
    const id = await a.arquivo('igual.txt', 'x');
    const antes = await a.posicao();
    await a.enviar('igual.txt', 'x');
    expect(await versoes(id)).toEqual([]);
    expect(await a.mudancas(antes)).toEqual([]);
  });

  it('se só a resposta da confirmação se perde, o conteúdo novo fica', async () => {
    const id = await a.arquivo('resposta.txt', 'antes');
    const real = t.banco.transaction.bind(t.banco) as (f: unknown) => Promise<unknown>;
    const espiao = jest.spyOn(t.banco, 'transaction').mockImplementationOnce(async (f: unknown) => {
      await real(f);
      throw new Error('a conexão caiu');
    });
    const r = await a.enviar('resposta.txt', 'depois');
    espiao.mockRestore();
    expect(r.get('X-Conceito-Item')).toBe(id);
    expect(await a.lerDisco('resposta.txt')).toBe('depois');
    expect(await versoes(id)).toHaveLength(1);
  });

  it('não apaga a versão que sobrou de uma queda de energia', async () => {
    const id = await a.arquivo('apagao.txt', 'anterior');
    // Caiu entre a troca no disco e a confirmação no banco.
    const pasta = join(t.dados, '.versoes', id);
    await mkdir(pasta, { recursive: true });
    await rename(a.noDisco('apagao.txt'), join(pasta, '1'));
    await writeFile(a.noDisco('apagao.txt'), 'novo');
    await a.enviar('apagao.txt', 'novo');
    expect(await a.lerDisco('apagao.txt')).toBe('novo');
    expect(await readFile(join(pasta, '1'), 'utf8')).toBe('anterior');
  });

  it('ETag vazia quer dizer que o arquivo não deve existir', async () => {
    expect((await a.enviar('unico.txt', '1', { etag: '' })).status).toBe(201);
    expect((await a.enviar('unico.txt', '2', { etag: '' })).status).toBe(412);
  });

  it('com ETag esperada, não passa por cima de uma edição desconhecida', async () => {
    const etag = (await a.enviar('disputado.txt', 'v1', { etag: '' })).get('X-Conceito-Etag')!;
    expect((await a.enviar('disputado.txt', 'v2', { etag })).status).toBe(201);
    for (const velha of [etag, '']) {
      const r = await a.enviar('disputado.txt', 'perdida', { etag: velha }).buffer(true);
      expect([r.status, JSON.parse(r.text).code]).toEqual([412, 'mudou_no_servidor']);
    }
    expect(await a.lerDisco('disputado.txt')).toBe('v2');
  });

  it('uma falha no meio da troca deixa o arquivo original intacto', async () => {
    const id = await a.arquivo('valioso.txt', 'original');
    const disco = t.app.get(DiscoService);
    jest.spyOn(disco, 'mover').mockImplementationOnce(async () => {
      throw new Error('disco falhou');
    });
    expect((await a.enviar('valioso.txt', 'novo')).status).toBe(500);
    // Agora a troca acontece no disco, mas o banco recusa a confirmação.
    await t.banco.query(
      `CREATE FUNCTION falhar() RETURNS trigger AS $$ BEGIN RAISE 'banco falhou'; END $$ LANGUAGE plpgsql;
       CREATE CONSTRAINT TRIGGER falha AFTER INSERT ON changes
         DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION falhar()`,
    );
    expect((await a.enviar('valioso.txt', 'novo')).status).toBe(500);
    await t.banco.query('DROP TRIGGER falha ON changes; DROP FUNCTION falhar()');

    expect(await a.lerDisco('valioso.txt')).toBe('original');
    expect(await versoes(id)).toEqual([]);
    expect(await temporarios()).toEqual([]);
    // E o próximo envio funciona normalmente.
    expect((await a.enviar('valioso.txt', 'novo')).status).toBe(201);
    expect(await versoes(id)).toHaveLength(1);
  });

  it('a limpeza respeita o número e os dias', async () => {
    const id = await a.arquivo('muitas.txt', 'v0');
    for (let i = 1; i <= 12; i++) await a.enviar('muitas.txt', `v${i}`);
    await t.app.get(LimpezaService).executar();
    const restantes = await versoes(id);
    expect(restantes.map((v) => v.numero)).toEqual([12, 11, 10, 9, 8, 7, 6, 5, 4, 3]);
    expect(await readdir(join(t.dados, '.versoes', id))).toHaveLength(10);
    await t.banco.query(
      `UPDATE versions SET criado_em = now() - interval '31 days' WHERE node_id = $1 AND n < 12`,
      [id],
    );
    await t.app.get(LimpezaService).executar();
    expect((await versoes(id)).map((v) => v.numero)).toEqual([12]);
    expect(await a.lerDisco('muitas.txt')).toBe('v12');
  });
});

describe('envio tus', () => {
  const criar = (n: Nuvem, nome: string, tamanho: number, extra: Record<string, string> = {}) =>
    n.cliente.post('/api/v1/uploads').set({
      'Tus-Resumable': '1.0.0',
      'Upload-Length': String(tamanho),
      'Upload-Metadata': meta({ espacoId: n.empresa, nome, ...extra }),
    });
  const pedaco = (n: Nuvem, url: string, inicio: number, dados: Buffer) =>
    n.cliente
      .patch(url)
      .set({
        'Tus-Resumable': '1.0.0',
        'Upload-Offset': String(inicio),
        'Content-Type': 'application/offset+octet-stream',
      })
      .send(dados);
  const head = (n: Nuvem, url: string) => n.cliente.head(url).set('Tus-Resumable', '1.0.0');

  it('retoma de onde parou e só cria o arquivo no fim', async () => {
    const dados = Buffer.alloc(3_000_000, 'abc');
    const url = (await criar(a, 'grande.bin', dados.length, { mtime: '1700000000000' })).get(
      'Location',
    )!;
    expect((await pedaco(a, url, 0, dados.subarray(0, 1_000_000))).status).toBe(204);
    expect(await a.nomes()).not.toContain('grande.bin');

    const h = await head(a, url);
    expect(h.get('Upload-Offset')).toBe('1000000');
    expect((await pedaco(a, url, 0, dados)).status).toBe(409);
    const fim = await pedaco(a, url, 1_000_000, dados.subarray(1_000_000));
    expect(fim.status).toBe(204);

    const id = fim.get('X-Conceito-Item');
    const item = (await a.cliente.get(`/api/v1/itens/${id}`)).body;
    expect(item).toMatchObject({ tamanho: 3_000_000, mtime: '2023-11-14T22:13:20.000Z' });
    expect((await stat(a.noDisco('grande.bin'))).mtimeMs).toBe(1700000000000);
    // Quem perdeu a última resposta descobre que terminou, sem reenviar.
    const perdido = await head(a, url);
    expect(perdido.get('Upload-Offset')).toBe('3000000');
    expect(perdido.get('X-Conceito-Item')).toBe(id);
    expect(await temporarios()).toEqual([]);
  });

  it('aceita arquivo de 0 byte', async () => {
    const r = await criar(a, 'vazio.txt', 0);
    expect(r.status).toBe(201);
    expect(await a.lerDisco('vazio.txt')).toBe('');
  });

  it('outra pessoa não vê, continua nem apaga o envio', async () => {
    const url = (await criar(a, 'meu.txt', 4)).get('Location')!;
    expect((await head(b, url)).status).toBe(404);
    expect((await pedaco(b, url, 0, Buffer.from('mal!'))).status).toBe(404);
    expect((await b.cliente.delete(url).set('Tus-Resumable', '1.0.0')).status).toBe(404);
    expect((await a.cliente.get(url)).status).toBe(405);
    expect((await pedaco(a, url, 0, Buffer.from('meu!'))).status).toBe(204);
    expect(await a.lerDisco('meu.txt')).toBe('meu!');
  });

  it('um envio completo que não foi finalizado não passa por salvo', async () => {
    const url = (await criar(a, 'queda.txt', 4)).get('Location')!;
    await writeFile(join(t.dados, '.tmp/tus', url.split('/').at(-1)!), 'abcd');
    expect((await head(a, url)).status).toBe(410);
    expect(await a.nomes()).not.toContain('queda.txt');
  });

  it('o registro de um envio não é acessível como se fosse outro envio', async () => {
    const r = await a.cliente.post('/api/v1/uploads').set({
      'Tus-Resumable': '1.0.0',
      'Upload-Length': '4',
      'Upload-Metadata': meta({ espacoId: a.empresa, nome: 'alheio.bin' }),
    });
    const url = r.get('Location')!;
    const apagar = await b.cliente.delete(`${url}.json`).set('Tus-Resumable', '1.0.0');
    expect(apagar.status).toBe(404);
    expect((await head(a, url)).status).toBe(200);
    await a.cliente.delete(url).set('Tus-Resumable', '1.0.0');
  });

  it('apaga só os envios parados há mais de 7 dias', async () => {
    const [velho, novo] = await Promise.all(
      ['velho.bin', 'novo.bin'].map(async (n) => (await criar(a, n, 9)).get('Location')!),
    );
    const antigo = new Date(Date.now() - 8 * 86_400_000);
    await utimes(join(t.dados, '.tmp/tus', velho!.split('/').at(-1)!), antigo, antigo);
    await t.app.get(EnvioTusService).limparVencidos();
    expect((await head(a, velho!)).status).toBe(404);
    expect((await head(a, novo!)).status).toBe(200);
    await a.cliente.delete(novo!).set('Tus-Resumable', '1.0.0');
  });

  it('recusa na criação: nome ruim, espaço alheio, falta de espaço, sem login, sem CSRF', async () => {
    expect((await criar(a, '../x', 1)).status).toBe(400);
    expect((await criar(a, 'x.txt', 1, { espacoId: b.pessoal })).status).toBe(404);
    expect((await criar(a, 'x.txt', 1e15)).status).toBe(507);
    expect((await request(t.http).post('/api/v1/uploads')).status).toBe(401);
    const { cookie } = await t.entrar('semcsrf@exemplo.com');
    const r = await request(t.http).post('/api/v1/uploads').set('Cookie', cookie);
    expect(r.status).toBe(403);
    expect(await temporarios()).toEqual([]);
  });
});

describe('download', () => {
  it('atende Range e If-None-Match', async () => {
    const id = await a.arquivo('faixa.txt', '0123456789');
    const url = `/api/v1/itens/${id}/conteudo`;
    const inteiro = await a.cliente.get(url);
    expect(inteiro.get('Accept-Ranges')).toBe('bytes');
    expect(inteiro.get('Content-Disposition')).toContain('attachment');
    const etag = inteiro.get('ETag')!;

    const parte = await a.cliente.get(url).set('Range', 'bytes=2-4').buffer(true);
    expect([parte.status, parte.text, parte.get('Content-Range')]).toEqual([
      206,
      '234',
      'bytes 2-4/10',
    ]);
    expect((await a.cliente.get(url).set('If-None-Match', etag)).status).toBe(304);
    expect((await a.cliente.get(url).set('Range', 'bytes=50-')).status).toBe(416);
    // Se o arquivo mudou, If-Range devolve tudo em vez de misturar pedaços de versões.
    const velho = await a.cliente.get(url).set({ Range: 'bytes=2-4', 'If-Range': '"outra"' });
    expect(velho.status).toBe(200);
  });

  it('HTML e SVG nunca abrem no navegador; PDF abre se pedido', async () => {
    for (const n of ['pagina.html', 'desenho.svg']) {
      const id = await a.arquivo(n, '<script>alert(1)</script>');
      const r = await a.cliente.get(`/api/v1/itens/${id}/conteudo?abrir=1`);
      expect(r.get('Content-Disposition')).toMatch(/^attachment/);
      expect(r.get('Content-Type')).toBe('application/octet-stream');
      expect(r.get('X-Content-Type-Options')).toBe('nosniff');
      expect(r.get('Content-Security-Policy')).toContain("default-src 'none'");
    }
    const id = await a.arquivo('ação "1".pdf'.replaceAll('"', "'"), '%PDF');
    const r = await a.cliente.get(`/api/v1/itens/${id}/conteudo?abrir=1`);
    expect(r.get('Content-Type')).toBe('application/pdf');
    expect(r.get('Content-Disposition')).toBe(
      `inline; filename="a__o '1'.pdf"; filename*=UTF-8''a%C3%A7%C3%A3o%20%271%27.pdf`,
    );
  });

  it('arquivo oculto baixa e pasta vira zip', async () => {
    const id = await a.arquivo('.env', 'x');
    expect((await a.cliente.get(`/api/v1/itens/${id}/conteudo`)).status).toBe(200);
    const p = await a.pasta('NaoBaixa');
    await a.arquivo('dentro.txt', 'oi', p);
    const r = await a.cliente.get(`/api/v1/itens/${p}/conteudo`);
    expect(r.status).toBe(200);
    expect(r.get('Content-Type')).toContain('zip');
    expect(r.get('Content-Disposition')).toContain('NaoBaixa.zip');
    expect(existsSync(a.noDisco('.env'))).toBe(true);
  });
});
