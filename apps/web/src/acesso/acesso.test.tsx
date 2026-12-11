import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { abrir, Falha, simularApi, usuario } from '../apoio-teste';

const google = vi.hoisted(() => ({
  entrarComGoogle: vi.fn(),
  tokenDoRetorno: vi.fn(),
  googleConfigurado: true,
}));
vi.mock('./google', () => google);

const semSessao = new Falha(401, { code: 'nao_autenticado', message: 'Entre para continuar' });

it('entra com o Google trocando o token pela sessão', async () => {
  google.entrarComGoogle.mockResolvedValue('token-google');
  google.tokenDoRetorno.mockResolvedValue(null);
  const pedidos = simularApi({ 'GET /auth/session': semSessao, 'POST /auth/session': usuario });
  abrir();
  await userEvent.click(await screen.findByRole('button', { name: 'Entrar com o Google' }));
  expect(await screen.findByRole('link', { name: 'Empresa' })).toBeTruthy();
  const troca = pedidos.find((p) => p.rota === 'POST /auth/session')!;
  expect(troca.corpo).toEqual({ idToken: 'token-google' });
  expect(troca.cabecalhos.get('X-Conceito-CSRF')).toBe('1');
});

it('termina sozinho o login que voltou por redirecionamento', async () => {
  google.tokenDoRetorno.mockResolvedValue('token-do-retorno');
  simularApi({ 'GET /auth/session': semSessao, 'POST /auth/session': usuario });
  abrir();
  expect(await screen.findByRole('link', { name: 'Empresa' })).toBeTruthy();
});

it('conta fora da lista vê a tela de acesso negado', async () => {
  google.entrarComGoogle.mockResolvedValue('t');
  google.tokenDoRetorno.mockResolvedValue(null);
  simularApi({
    'GET /auth/session': semSessao,
    'POST /auth/session': new Falha(403, { code: 'acesso_nao_autorizado', message: 'x' }),
  });
  abrir();
  await userEvent.click(await screen.findByRole('button', { name: 'Entrar com o Google' }));
  expect((await screen.findByRole('alert')).textContent).toContain('não tem acesso');
  await userEvent.click(screen.getByRole('button', { name: 'Entrar com outra conta' }));
  expect(screen.getByRole('button', { name: 'Entrar com o Google' })).toBeTruthy();
});

it('acesso de emergência mostra o erro do servidor', async () => {
  google.tokenDoRetorno.mockResolvedValue(null);
  simularApi({
    'GET /auth/session': semSessao,
    'POST /auth/emergencia': new Falha(429, { code: 'x', message: 'Muitas tentativas' }),
  });
  abrir();
  await userEvent.click(await screen.findByRole('button', { name: 'Acesso de emergência' }));
  await userEvent.type(screen.getByLabelText('E-mail do administrador'), 'a@b.co');
  await userEvent.type(screen.getByLabelText('Senha de emergência'), 'errada');
  await userEvent.click(screen.getByRole('button', { name: 'Entrar' }));
  expect((await screen.findByRole('alert')).textContent).toBe('Muitas tentativas');
});

it('volta ao login quando a sessão termina no meio do uso', async () => {
  simularApi({ 'GET /lixeira': semSessao });
  abrir('/lixeira');
  expect((await screen.findByRole('alert')).textContent).toContain('sessão terminou');
});
