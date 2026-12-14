import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, expect, test, vi } from 'vitest';
import type { EstadoDoApp, Ponte } from './ponte';

const ponte = vi.hoisted(() => ({}) as Record<keyof Ponte, ReturnType<typeof vi.fn>>);
vi.mock('@capacitor/core', () => ({ registerPlugin: () => ponte }));
const { App } = await import('./App');

const tudo = { arquivos: true, localizacao: true, avisos: true, bateria: true };
const dentro: EstadoDoApp = {
  conta: { modo: 'ssh', servidor: '192.0.2.1', email: 'ana@exemplo.com' },
  regras: { quando: 'parado', soWifi: true },
  permissoes: tudo,
  wifi: true,
  pastas: [{ id: 7, caminho: 'DCIM/Camera', destino: 'Celular/Camera', subpastas: false }],
  enviados: 3,
  pendentes: 2,
  erros: 0,
  liberados: 1,
  bytesEnviados: 3 * 1024 ** 2,
  limpeza: { exigirBackup: true },
};
let estado: EstadoDoApp;

beforeEach(() => {
  estado = { ...dentro };
  Object.assign(ponte, {
    estado: vi.fn(async () => estado),
    entrar: vi.fn(async () => ({ nome: 'Ana' })),
    cancelarEntrada: vi.fn(async () => {}),
    sair: vi.fn(async () => {}),
    listarPastas: vi.fn(async () => ({ arquivos: 4, pastas: ['DCIM', 'Download'] })),
    espacos: vi.fn(async () => ({
      espacos: [
        { id: 'e', tipo: 'empresa', nome: 'Empresa' },
        { id: 'p', tipo: 'pessoal', nome: 'Pessoal' },
      ],
    })),
    incluirPasta: vi.fn(async () => {}),
    esquecerPasta: vi.fn(async () => {}),
    definirRegras: vi.fn(async () => {}),
    enviarAgora: vi.fn(async () => {}),
    definirLimpeza: vi.fn(async () => {}),
    limparAgora: vi.fn(async () => {}),
    historico: vi.fn(async () => ({ enviados: [], erros: [], liberados: [] })),
    pedirPermissao: vi.fn(async () => {}),
  });
});

test('na primeira vez por SSH mostra o comando para autorizar', async () => {
  estado = { ...dentro, conta: undefined };
  ponte.entrar.mockRejectedValueOnce({
    code: 'nao_autorizado',
    message: 'x',
    data: { comando: 'sudo bash scripts/acesso-ssh.sh autorizar OnePlus' },
  });
  render(<App />);
  await userEvent.type(await screen.findByLabelText('Endereço do servidor'), '192.0.2.1');
  await userEvent.click(screen.getByRole('button', { name: 'Entrar com o Google' }));
  expect(await screen.findByText(/acesso-ssh.sh autorizar OnePlus/)).toBeTruthy();
  expect(ponte.entrar).toHaveBeenCalledWith({
    modo: 'ssh',
    servidor: '192.0.2.1',
    google: true,
  });
});

test('o login do Google pode ser cancelado enquanto espera o navegador', async () => {
  estado = { ...dentro, conta: undefined };
  let desistir = (_: unknown) => {};
  ponte.entrar.mockReturnValueOnce(new Promise((_, nao) => (desistir = nao)));
  ponte.cancelarEntrada.mockImplementationOnce(async () =>
    desistir({ code: 'cancelado', message: 'O login foi cancelado' }),
  );
  render(<App />);
  await userEvent.type(await screen.findByLabelText('Endereço do servidor'), '192.0.2.1');
  await userEvent.click(screen.getByRole('button', { name: 'Entrar com o Google' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Cancelar' }));
  expect(await screen.findByRole('button', { name: 'Entrar com o Google' })).toBeTruthy();
  expect(screen.queryByRole('alert')).toBeNull();
});

test('também entra com uma senha de app', async () => {
  estado = { ...dentro, conta: undefined };
  render(<App />);
  await userEvent.type(await screen.findByLabelText('Endereço do servidor'), '192.0.2.1');
  await userEvent.click(screen.getByRole('button', { name: 'Usar uma senha de app' }));
  await userEvent.type(screen.getByLabelText('E-mail'), 'ana@exemplo.com');
  await userEvent.type(screen.getByLabelText('Senha de app'), 'segredo');
  await userEvent.click(screen.getByRole('button', { name: 'Entrar' }));
  expect(ponte.entrar).toHaveBeenCalledWith({
    modo: 'ssh',
    servidor: '192.0.2.1',
    email: 'ana@exemplo.com',
    senha: 'segredo',
  });
});

test('com o acesso recusado, pede para entrar de novo', async () => {
  estado = { ...dentro, bloqueio: 'A senha deste celular foi recusada' };
  render(<App />);
  expect(await screen.findByText(/foi recusada/)).toBeTruthy();
  expect((screen.getByLabelText('Endereço do servidor') as HTMLInputElement).value).toBe(
    '192.0.2.1',
  );
});

test('sem Wi-Fi pergunta antes de usar os dados do celular', async () => {
  estado = { ...dentro, wifi: false };
  render(<App />);
  await userEvent.click(await screen.findByRole('button', { name: 'Enviar agora' }));
  expect(ponte.enviarAgora).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole('button', { name: 'Usar dados do celular' }));
  expect(ponte.enviarAgora).toHaveBeenCalledWith({ dadosMoveis: true });
});

test('inclui a câmera no espaço pessoal e avisa sobre a Empresa', async () => {
  render(<App />);
  await userEvent.click(await screen.findByRole('button', { name: 'Incluir pasta' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Câmera' }));
  await waitFor(() =>
    expect((screen.getByLabelText('Espaço na nuvem') as HTMLSelectElement).value).toBe('p'),
  );
  await userEvent.selectOptions(screen.getByLabelText('Espaço na nuvem'), 'e');
  expect(screen.getByText(/visto por todos/)).toBeTruthy();
  await userEvent.selectOptions(screen.getByLabelText('Espaço na nuvem'), 'p');
  await userEvent.click(screen.getByRole('button', { name: 'Enviar esta pasta' }));
  expect(ponte.incluirPasta).toHaveBeenCalledWith({
    caminho: 'DCIM/Camera',
    espacoId: 'p',
    destino: 'Celular/Camera',
    subpastas: false,
  });
});

test('mostra só as permissões que faltam e muda as regras', async () => {
  estado = { ...dentro, permissoes: { ...tudo, bateria: false } };
  render(<App />);
  await userEvent.click(
    await screen.findByRole('button', { name: 'Permitir: Funcionar com a tela apagada' }),
  );
  expect(ponte.pedirPermissao).toHaveBeenCalledWith({ qual: 'bateria' });
  expect(screen.queryByText('Acesso aos arquivos')).toBeNull();
  await userEvent.selectOptions(screen.getByLabelText('Quando enviar'), 'carregando');
  expect(ponte.definirRegras).toHaveBeenCalledWith({ quando: 'carregando', soWifi: true });
});

test('a limpeza vem desligada, e ao ligar sugere 5 meses', async () => {
  render(<App />);
  expect(await screen.findByText(/^Desligado: o app só copia/)).toBeTruthy();
  await userEvent.click(screen.getByRole('button', { name: 'Apagar sozinho depois de um tempo' }));
  expect((screen.getByLabelText('Quanto tempo depois do envio') as HTMLSelectElement).value).toBe(
    '5',
  );
  expect(ponte.definirLimpeza).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole('button', { name: 'Ligar a limpeza' }));
  expect(ponte.definirLimpeza).toHaveBeenCalledWith({ meses: 5, exigirBackup: true });
});

test('com a limpeza ligada, dá para desligar e para dispensar o backup', async () => {
  estado = { ...dentro, limpeza: { meses: 3, exigirBackup: true } };
  render(<App />);
  await userEvent.click(await screen.findByRole('button', { name: 'Desligar a limpeza' }));
  expect(ponte.definirLimpeza).toHaveBeenCalledWith({ meses: undefined, exigirBackup: true });
  ponte.definirLimpeza.mockClear();
  await userEvent.click(screen.getByLabelText(/Só apagar o que já está no backup/));
  expect(ponte.definirLimpeza).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole('button', { name: 'Apagar mesmo sem backup' }));
  expect(ponte.definirLimpeza).toHaveBeenCalledWith({ meses: 3, exigirBackup: false });
});

test('para apagar tudo é preciso digitar a frase', async () => {
  render(<App />);
  const abrir = () =>
    userEvent.click(screen.getByRole('button', { name: 'Apagar agora tudo o que já foi enviado' }));
  await screen.findByText('DCIM/Camera');
  await abrir();
  await userEvent.click(screen.getByRole('button', { name: 'Fechar' }));
  expect(screen.queryByRole('dialog')).toBeNull();
  await abrir();
  const botao = screen.getByRole('button', { name: 'Apagar do celular' }) as HTMLButtonElement;
  await userEvent.type(screen.getByLabelText(/Para confirmar, digite/), 'apagar');
  expect(botao.disabled).toBe(true);
  await userEvent.type(screen.getByLabelText(/Para confirmar, digite/), ' do celular');
  await userEvent.click(botao);
  expect(ponte.limparAgora).toHaveBeenCalledWith({ confirmacao: 'apagar do celular' });
});
