import { existsSync } from 'node:fs';
import { mkdir, readdir, rename, rm, utimes, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { afterAll, beforeAll, beforeEach, describe, expect, it } from '@jest/globals';
import { LimpezaService } from '../src/arquivos/limpeza.service.js';
import { ReconciliacaoService } from '../src/arquivos/reconciliacao.service.js';
import { criarAppDeTeste, type AppDeTeste } from './apoio/app.js';
import { nuvem, type Nuvem } from './apoio/nuvem.js';

let t: AppDeTeste;
let a: Nuvem;
let b: Nuvem;
let reconciliacao: ReconciliacaoService;
beforeAll(async () => {
  t = await criarAppDeTeste();
  a = await nuvem(t, (await t.entrar('ana@exemplo.com')).cliente);
  b = await nuvem(t, (await t.entrar('beto@exemplo.com')).cliente);
  reconciliacao = t.app.get(ReconciliacaoService);
});
afterAll(() => t?.fechar());

const excluir = async (id: string) =>
  expect((await a.cliente.delete(`/api/v1/itens/${id}`)).status).toBe(204);
const lixeira = async (n = a) =>
  (await n.cliente.get('/api/v1/lixeira')).body as { id: string; caminhoOriginal: string }[];
const naLixeira = async (caminho: string) =>
  (await lixeira()).find((i) => i.caminhoOriginal === caminho)!.id;
const restaurar = (id: string) => a.cliente.post(`/api/v1/lixeira/${id}/restaurar`);

describe('lixeira', () => {
  it('exclui uma pasta inteira e restaura no mesmo lugar, com os mesmos ids', async () => {
    const p = await a.pasta('Projeto');
    const s = await a.pasta('Sub', p);
    const f = await a.arquivo('x.txt', 'x', s);
    await excluir(p);
    expect(existsSync(a.noDisco('Projeto'))).toBe(false);
    expect((await a.cliente.get(`/api/v1/itens/${f}`)).status).toBe(404);

    expect((await restaurar(await naLixeira('Projeto'))).body.id).toBe(p);
    expect(await a.lerDisco('Projeto', 'Sub', 'x.txt')).toBe('x');
    expect((await a.cliente.get(`/api/v1/itens/${f}/conteudo`)).status).toBe(200);
    expect(await lixeira()).toEqual([]);
    expect(await readdir(join(t.dados, '.lixeira'))).toEqual([]);
  });

  it('restaurar com o nome ocupado numera, sem tocar no item atual', async () => {
    const f = await a.arquivo('nota.txt', 'antiga');
    await excluir(f);
    await a.arquivo('nota.txt', 'atual');
    expect((await restaurar(await naLixeira('nota.txt'))).body.nome).toBe('nota (2).txt');
    expect(await a.lerDisco('nota.txt')).toBe('atual');
    expect(await a.lerDisco('nota (2).txt')).toBe('antiga');
  });

  it('recria o caminho quando a pasta foi apagada de vez', async () => {
    const p = await a.pasta('Some');
    const s = await a.pasta('Dentro', p);
    await excluir(await a.arquivo('r.txt', 'r', s));
    await excluir(p);
    const apagar = await a.cliente.delete(`/api/v1/lixeira/${await naLixeira('Some')}`);
    expect(apagar.status).toBe(204);
    // O item excluído antes, de dentro da pasta, sobrevive ao expurgo dela.
    expect((await restaurar(await naLixeira('Some/Dentro/r.txt'))).status).toBe(200);
    expect(await a.lerDisco('Some', 'Dentro', 'r.txt')).toBe('r');
  });

  it('volta para a pasta de origem mesmo renomeada', async () => {
    const p = await a.pasta('Nome antigo');
    await excluir(await a.arquivo('volta.txt', 'v', p));
    await a.cliente.patch(`/api/v1/itens/${p}`).send({ nome: 'Nome novo' });
    await restaurar(await naLixeira('Nome antigo/volta.txt'));
    expect(await a.lerDisco('Nome novo', 'volta.txt')).toBe('v');
  });

  it('restaurar a pasta não ressuscita o que foi excluído antes dela', async () => {
    const p = await a.pasta('Parcial');
    await excluir(await a.arquivo('fora.txt', 'f', p));
    await a.arquivo('fica.txt', 'f', p);
    await excluir(p);
    await restaurar(await naLixeira('Parcial'));
    expect(await a.nomes(p)).toEqual(['fica.txt']);
    expect((await restaurar(await naLixeira('Parcial/fora.txt'))).status).toBe(200);
    expect(await a.nomes(p)).toEqual(['fica.txt', 'fora.txt']);
  });

  it('mover uma pasta do Pessoal para a Empresa não leva o que já estava na lixeira', async () => {
    const p = await a.pasta('Levada', null, a.pessoal);
    const r = await a.enviar('segredo.txt', 's', { espacoId: a.pessoal, pastaId: p });
    await excluir(r.get('X-Conceito-Item')!);
    const mover = { espacoId: a.empresa, pastaId: null };
    expect((await a.cliente.patch(`/api/v1/itens/${p}`).send({ local: mover })).status).toBe(200);
    const caminho = 'Levada/segredo.txt';
    expect((await lixeira(b)).map((i) => i.caminhoOriginal)).not.toContain(caminho);
    // E a dona ainda o recupera, no Pessoal.
    const volta = await restaurar(await naLixeira(caminho));
    expect(volta.status).toBe(200);
    expect(volta.body.espacoId ?? a.pessoal).toBe(a.pessoal);
    expect(await a.nomes()).not.toContain('segredo.txt');
  });

  it('não mostra nem deixa mexer na lixeira pessoal do outro', async () => {
    const p = await a.pasta('Privada', null, a.pessoal);
    await excluir(p);
    const id = await naLixeira('Privada');
    expect((await lixeira(b)).map((i) => i.caminhoOriginal)).not.toContain('Privada');
    expect((await b.cliente.post(`/api/v1/lixeira/${id}/restaurar`)).status).toBe(404);
    expect((await b.cliente.delete(`/api/v1/lixeira/${id}`)).status).toBe(404);
    expect((await b.cliente.delete(`/api/v1/espacos/${a.pessoal}/lixeira`)).status).toBe(404);
  });

  it('a limpeza apaga só o que venceu, com as versões', async () => {
    const velho = await a.arquivo('velho.txt', '1');
    await a.enviar('velho.txt', '2');
    const novo = await a.arquivo('recente.txt', '1');
    await excluir(velho);
    await excluir(novo);
    await t.banco.query(
      `UPDATE trash SET excluido_em = now() - interval '31 days' WHERE node_id = $1`,
      [velho],
    );
    await t.app.get(LimpezaService).executar();
    const nomes = (await lixeira()).map((i) => i.caminhoOriginal);
    expect(nomes).toContain('recente.txt');
    expect(nomes).not.toContain('velho.txt');
    expect(existsSync(join(t.dados, '.versoes', velho))).toBe(false);
  });
});

it('registra cada mudança em ordem', async () => {
  const inicio = await a.posicao();
  const p = await a.pasta('Diario');
  const f = await a.arquivo('d.txt', '1', p);
  await a.enviar('d.txt', '2', { pastaId: p });
  await a.cliente.patch(`/api/v1/itens/${f}`).send({ nome: 'e.txt' });
  await excluir(f);
  await restaurar(await naLixeira('Diario/e.txt'));
  expect((await a.mudancas(inicio)).map((m) => `${m.tipo} ${m.caminho}`)).toEqual([
    'create Diario',
    'create Diario/d.txt',
    'update Diario/d.txt',
    'move Diario/e.txt',
    'delete Diario/e.txt',
    'restore Diario/e.txt',
  ]);
  const pagina = (await a.cliente.get(`/api/v1/changes?since=${inicio}&limite=2`)).body;
  expect(pagina.temMais).toBe(true);
  expect(pagina.mudancas).toHaveLength(2);
  expect(pagina.posicao).toBe(pagina.mudancas[1].seq);
});

describe('reconciliação', () => {
  beforeEach(() => reconciliacao.executar(true));

  it('descobre arquivos e pastas criados, alterados e apagados por fora', async () => {
    const p = await a.pasta('Externo');
    const muda = await a.arquivo('muda.txt', 'antes', p);
    const some = await a.arquivo('some.txt', 'x', p);
    const inicio = await a.posicao();

    await mkdir(a.noDisco('Externo', 'Nova'));
    await writeFile(a.noDisco('Externo', 'Nova', 'n.txt'), 'novo');
    await writeFile(a.noDisco('Externo', 'muda.txt'), 'depois');
    await rm(a.noDisco('Externo', 'some.txt'));

    const r = await reconciliacao.executar();
    expect(r).toMatchObject({ novos: 2, alterados: 1, sumidos: 1, pausada: false });
    expect(await a.nomes(p)).toEqual(['Nova', 'muda.txt']);
    const baixado = await a.cliente.get(`/api/v1/itens/${muda}/conteudo`).buffer(true);
    expect(baixado.text).toBe('depois');
    expect((await a.cliente.get(`/api/v1/itens/${some}`)).status).toBe(404);
    const tipos = (await a.mudancas(inicio)).map((m) => `${m.tipo} ${m.caminho}`).sort();
    expect(tipos).toEqual([
      'create Externo/Nova',
      'create Externo/Nova/n.txt',
      'delete Externo/some.txt',
      'update Externo/muda.txt',
    ]);
    expect(await reconciliacao.executar()).toMatchObject({ novos: 0, alterados: 0, sumidos: 0 });
  });

  it('um item apagado por fora não volta junto com a pasta', async () => {
    const p = await a.pasta('Volta');
    await a.arquivo('sumiu.txt', 'x', p);
    await rm(a.noDisco('Volta', 'sumiu.txt'));
    await reconciliacao.executar();
    await excluir(p);
    await restaurar(await naLixeira('Volta'));
    expect(await a.nomes(p)).toEqual([]);
  });

  it('se sumirem itens demais, para e não propaga a exclusão', async () => {
    const p = await a.pasta('Montagem');
    for (let i = 0; i < 12; i++) await a.arquivo(`${i}.txt`, `${i}`, p);
    const inicio = await a.posicao();
    await rename(a.noDisco('Montagem'), join(t.dados, 'desmontada'));
    const r = await reconciliacao.executar();
    expect(r).toMatchObject({ pausada: true, sumidos: 0 });
    expect(await a.mudancas(inicio)).toEqual([]);
    await rename(join(t.dados, 'desmontada'), a.noDisco('Montagem'));
    expect(await reconciliacao.executar()).toMatchObject({ pausada: false, sumidos: 0 });
    expect(await a.nomes(p)).toHaveLength(12);
  });

  it('não sobe se o disco de dados não é o nosso', async () => {
    await rename(join(t.dados, '.conceito-cloud'), join(t.dados, 'marca'));
    await expect(reconciliacao.prepararDisco()).rejects.toThrow(/está montado/);
    await rename(join(t.dados, 'marca'), join(t.dados, '.conceito-cloud'));
  });

  it('limpa temporários órfãos, mas não envios que podem ser retomados', async () => {
    await writeFile(join(t.dados, '.tmp', 'orfao'), 'x');
    await writeFile(join(t.dados, '.tmp/tus', 'retomavel'), 'x');
    await reconciliacao.prepararDisco();
    expect(await readdir(join(t.dados, '.tmp'))).toEqual(['tus']);
    expect(await readdir(join(t.dados, '.tmp/tus'))).toEqual(['retomavel']);
    await rm(join(t.dados, '.tmp/tus/retomavel'));
  });

  it('readota uma versão sem registro e só apaga sobras sem dono depois de 30 dias', async () => {
    const id = await a.arquivo('caiu.txt', 'atual');
    await mkdir(join(t.dados, '.versoes', id), { recursive: true });
    await writeFile(join(t.dados, '.versoes', id, '1'), 'anterior');
    const sobra = join(t.dados, '.lixeira', 'sem-registro');
    await mkdir(sobra);
    await reconciliacao.executar();
    expect((await a.cliente.get(`/api/v1/itens/${id}/versoes`)).body).toMatchObject([
      { numero: 1, tamanho: 8 },
    ]);
    expect(existsSync(sobra)).toBe(true);
    const antigo = new Date(Date.now() - 31 * 86_400_000);
    await utimes(sobra, antigo, antigo);
    await reconciliacao.executar();
    expect(existsSync(sobra)).toBe(false);
  });

  it('avisa sobre nomes que o Windows não aceita, sem mexer neles', async () => {
    await writeFile(a.noDisco('a:b.txt'), 'x');
    const r = await reconciliacao.executar();
    expect(r.avisos).toContainEqual(expect.stringContaining('a:b.txt'));
    expect(existsSync(a.noDisco('a:b.txt'))).toBe(true);
    await rm(a.noDisco('a:b.txt'));
  });

  it('só o administrador pede a reconciliação', async () => {
    expect((await a.cliente.post('/api/v1/admin/reconciliar').send({})).status).toBe(403);
    const { cliente } = await t.entrar('chefe@exemplo.com', 'admin');
    expect((await cliente.post('/api/v1/admin/reconciliar').send({})).status).toBe(200);
  });
});
