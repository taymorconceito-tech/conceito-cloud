import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, expect, it, vi } from 'vitest';
import { abrir, Falha, simularApi } from '../apoio-teste';

const { irPara } = vi.hoisted(() => ({ irPara: vi.fn() }));
vi.mock('../comum/navegar', () => ({ irPara }));
beforeEach(() => irPara.mockClear());

const caminho = '/conectar-computador?porta=50123&estado=e1&desafio=d1&nome=PC%20da%20Ana';

it('mostra a conta e devolve o código ao programa', async () => {
  const pedidos = simularApi({ 'POST /auth/computador': { codigo: 'c/1' } });
  abrir(caminho);
  expect(await screen.findByText('ana@exemplo.com')).toBeTruthy();
  expect(irPara).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole('button', { name: 'Conectar' }));
  expect(pedidos.at(-1)!.corpo).toEqual({ nome: 'PC da Ana', desafio: 'd1' });
  expect(irPara).toHaveBeenCalledWith('http://127.0.0.1:50123/volta?codigo=c%2F1&estado=e1');
});

it('deixa trocar de conta sem perder o pedido', async () => {
  simularApi({ 'POST /auth/logout': undefined });
  abrir(caminho);
  await userEvent.click(await screen.findByRole('button', { name: 'Usar outra conta' }));
  expect(await screen.findByRole('button', { name: 'Entrar com o Google' })).toBeTruthy();
  expect(irPara).not.toHaveBeenCalled();
});

it('cancelar avisa o programa, e o erro da nuvem aparece aqui', async () => {
  simularApi({ 'POST /auth/computador': new Falha(400, { code: 'x', message: 'Não deu' }) });
  abrir(caminho);
  await userEvent.click(await screen.findByRole('button', { name: 'Conectar' }));
  expect((await screen.findByRole('alert')).textContent).toBe('Não deu');
  await userEvent.click(screen.getByRole('button', { name: 'Cancelar' }));
  expect(irPara).toHaveBeenCalledWith('http://127.0.0.1:50123/volta?cancelado=1&estado=e1');
});

it.each(['', '?porta=1@exemplo.com&estado=e&desafio=d', '?porta=80&desafio=d'])(
  'recusa um endereço incompleto ou torto: %s',
  async (consulta) => {
    simularApi({});
    abrir(`/conectar-computador${consulta}`);
    expect((await screen.findByRole('alert')).textContent).toContain('incompleto');
    expect(screen.queryByRole('button', { name: 'Conectar' })).toBeNull();
  },
);
