import { render } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { vi } from 'vitest';
import { App } from './App';

type Resposta = unknown | ((corpo: unknown) => unknown);
export class Falha {
  constructor(
    readonly status: number,
    readonly corpo: object,
  ) {}
}

export const usuario = { id: 'u1', email: 'ana@exemplo.com', nome: 'Ana', papel: 'admin' };
const EMPRESA = 'e1';
export const item = (nome: string, extra: object = {}) => ({
  id: nome,
  pastaId: null,
  nome,
  tipo: 'arquivo',
  tamanho: 2048,
  etag: 'a'.repeat(64),
  mtime: '2026-12-01T12:00:00.000Z',
  ...extra,
});

/** Simula a API. Chave: "MÉTODO /caminho", sem /api/v1 nem consulta. */
export function simularApi(rotas: Record<string, Resposta>) {
  const todas: Record<string, Resposta> = {
    'GET /auth/session': usuario,
    'GET /espacos': [
      { id: EMPRESA, tipo: 'empresa', nome: 'Empresa' },
      { id: 'p1', tipo: 'pessoal', nome: 'Pessoal' },
    ],
    'GET /espacos/e1/itens': { trilha: [], itens: [], proximo: null },
    ...rotas,
  };
  const pedidos: { rota: string; corpo: unknown; cabecalhos: Headers }[] = [];
  vi.stubGlobal('fetch', async (url: string, init: RequestInit = {}) => {
    const rota = `${init.method ?? 'GET'} ${url.replace('/api/v1', '').replace(/\?.*/, '')}`;
    const corpo = init.body ? JSON.parse(String(init.body)) : undefined;
    pedidos.push({ rota, corpo, cabecalhos: new Headers(init.headers) });
    if (!(rota in todas)) throw new Error(`rota não simulada: ${rota}`);
    const r = todas[rota];
    const valor = typeof r === 'function' ? (r as (c: unknown) => unknown)(corpo) : r;
    if (valor instanceof Falha) {
      return new Response(JSON.stringify(valor.corpo), { status: valor.status });
    }
    return valor === undefined
      ? new Response(null, { status: 204 })
      : new Response(JSON.stringify(valor));
  });
  return pedidos;
}

export const abrir = (caminho = '/') =>
  render(
    <MemoryRouter initialEntries={[caminho]}>
      <App />
    </MemoryRouter>,
  );
