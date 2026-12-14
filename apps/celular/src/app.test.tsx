import { act, render, screen, waitFor } from '@testing-library/react';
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
let ouvintes: (() => void)[];
/** O que o Android faz quando a pessoa usa o gesto de voltar. */
const gestoDeVoltar = () => act(async () => ouvintes.forEach((fn) => fn()));
const chave = (name: string) => screen.getByRole('switch', { name });
const clicar = async (name: string | RegExp) =>
  userEvent.click(await screen.findByRole('button', { name }));

beforeEach(() => {
  estado = { ...dentro };
  ouvintes = [];
  Object.assign(ponte, {
    estado: vi.fn(async () => estado),
    entrar: vi.fn(async () => ({ nome: 'Ana' })),
    cancelarEntrada: vi.fn(async () => {}),
    definirConexao: vi.fn(async () => {}),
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
    addListener: vi.fn(async (_: string, fn: () => void) => {
      ouvintes.push(fn);
      return { remove: async () => void (ouvintes = ouvintes.filter((o) => o !== fn)) };
    }),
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
  await clicar('Configurações');
  await clicar(/^Incluir pasta/);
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
  await clicar('Configurações');
  await userEvent.click(screen.getByLabelText('Só carregando'));
  expect(ponte.definirRegras).toHaveBeenCalledWith({ quando: 'carregando', soWifi: true });
});

test('a limpeza vem desligada, e ao ligar sugere 5 meses', async () => {
  render(<App />);
  await clicar('Configurações');
  expect(await screen.findByText(/^Desligado: o app só copia/)).toBeTruthy();
  await userEvent.click(chave('Apagar sozinho depois de um tempo'));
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
  await clicar('Configurações');
  expect(screen.getByText('3 meses depois do envio')).toBeTruthy();
  await userEvent.click(chave('Apagar sozinho depois de um tempo'));
  expect(ponte.definirLimpeza).toHaveBeenCalledWith({ meses: undefined, exigirBackup: true });
  ponte.definirLimpeza.mockClear();
  await userEvent.click(screen.getByLabelText(/Só apagar o que já está no backup/));
  expect(ponte.definirLimpeza).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole('button', { name: 'Apagar mesmo sem backup' }));
  expect(ponte.definirLimpeza).toHaveBeenCalledWith({ meses: 3, exigirBackup: false });
});

test('para apagar tudo é preciso digitar a frase', async () => {
  render(<App />);
  const abrir = () => userEvent.click(screen.getByRole('button', { name: /^Apagar agora tudo/ }));
  await clicar('Configurações');
  await screen.findByText('Vai para Celular/Camera');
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

test('as configurações ficam todas numa página, e o voltar leva ao início', async () => {
  render(<App />);
  await screen.findByRole('button', { name: 'Enviar agora' });
  expect(screen.queryByText('Pastas enviadas')).toBeNull();
  await clicar('Configurações');
  for (const titulo of [
    'Pastas enviadas',
    'Quando enviar',
    'Liberar espaço no celular',
    'Conexão com a nuvem',
    'Conta',
  ])
    expect(screen.getByRole('heading', { name: titulo })).toBeTruthy();
  await clicar('Voltar');
  expect(screen.getByRole('button', { name: 'Enviar agora' })).toBeTruthy();
});

test('o gesto de voltar do Android fecha a janela, depois volta tela por tela', async () => {
  render(<App />);
  await screen.findByRole('button', { name: 'Enviar agora' });
  expect(ouvintes).toHaveLength(0); // no início, o Android sai do app
  await clicar('Configurações');
  await userEvent.click(chave('Apagar sozinho depois de um tempo'));
  await gestoDeVoltar();
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(screen.getByRole('heading', { name: 'Configurações' })).toBeTruthy();

  await clicar(/^Incluir pasta/);
  await clicar('DCIM');
  await waitFor(() => expect(ouvintes).toHaveLength(1));
  await gestoDeVoltar();
  expect(screen.getByRole('button', { name: 'Câmera' })).toBeTruthy();
  await gestoDeVoltar();
  expect(screen.getByRole('heading', { name: 'Configurações' })).toBeTruthy();
  await waitFor(() => expect(ouvintes).toHaveLength(1));
  await gestoDeVoltar();
  expect(screen.getByRole('button', { name: 'Enviar agora' })).toBeTruthy();
  await waitFor(() => expect(ouvintes).toHaveLength(0));
});

test('troca de SSH para https sem sair da conta', async () => {
  render(<App />);
  await clicar('Configurações');
  await clicar(/^Por SSH/);
  const campo = () => screen.getByRole('textbox') as HTMLInputElement;
  expect(campo().value).toBe('192.0.2.1');
  await userEvent.click(screen.getByLabelText('Por um endereço https'));
  expect(campo().value).toBe('');
  await userEvent.type(campo(), 'nuvem.exemplo.ts.net');

  ponte.definirConexao.mockRejectedValueOnce({ code: 'erro', message: 'não respondeu' });
  await clicar('Testar e salvar');
  expect(await screen.findByText('não respondeu')).toBeTruthy();
  expect(campo().value).toBe('nuvem.exemplo.ts.net');

  await clicar('Testar e salvar');
  expect(ponte.definirConexao).toHaveBeenLastCalledWith({
    modo: 'https',
    servidor: 'nuvem.exemplo.ts.net',
  });
  expect(await screen.findByRole('heading', { name: 'Configurações' })).toBeTruthy();
  expect(ponte.sair).not.toHaveBeenCalled();
});

test('troca para o Tailscale, que roda dentro do app', async () => {
  render(<App />);
  await clicar('Configurações');
  await clicar(/^Por SSH/);
  await userEvent.click(screen.getByLabelText('Pelo Tailscale, de qualquer lugar'));
  expect(screen.getByText(/Não precisa do app do Tailscale/)).toBeTruthy();
  await userEvent.type(screen.getByLabelText('Nome do servidor no Tailscale'), 'casa');
  await clicar('Testar e salvar');
  expect(ponte.definirConexao).toHaveBeenLastCalledWith({ modo: 'tailscale', servidor: 'casa' });
});

test('num servidor novo mostra o comando, e voltar no meio do teste desiste da troca', async () => {
  render(<App />);
  await clicar('Configurações');
  await clicar(/^Por SSH/);
  ponte.definirConexao.mockRejectedValueOnce({
    code: 'nao_autorizado',
    message: 'x',
    data: { comando: 'sudo bash scripts/acesso-ssh.sh autorizar OnePlus' },
  });
  await clicar('Testar e salvar');
  expect(await screen.findByText(/autorizar OnePlus/)).toBeTruthy();

  ponte.definirConexao.mockReturnValueOnce(new Promise(() => {}));
  await clicar('Testar e salvar');
  await clicar('Voltar');
  expect(ponte.cancelarEntrada).toHaveBeenCalledOnce();
  expect(screen.getByRole('heading', { name: 'Configurações' })).toBeTruthy();
});

test('o erro de uma configuração aparece na própria página', async () => {
  ponte.definirRegras.mockRejectedValueOnce({ code: 'dados', message: 'Regra inválida' });
  render(<App />);
  await clicar('Configurações');
  await userEvent.click(screen.getByLabelText('Só no Wi-Fi'));
  expect((await screen.findByRole('alert')).textContent).toBe('Regra inválida');
});

test('do destino, volta à pasta em que estava, ou à lista se veio de uma sugestão', async () => {
  render(<App />);
  await clicar('Configurações');
  await clicar(/^Incluir pasta/);
  await clicar('Câmera');
  await clicar('Voltar');
  expect(await screen.findByRole('button', { name: 'Câmera' })).toBeTruthy();
  ponte.listarPastas.mockResolvedValue({ arquivos: 4, pastas: ['Camera'] });
  await clicar('DCIM');
  await clicar('Camera');
  await waitFor(() =>
    expect(
      (screen.getByRole('button', { name: 'Usar esta pasta' }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  await clicar('Usar esta pasta');
  await clicar('Voltar');
  expect(screen.getByText(/^Em DCIM\/Camera/)).toBeTruthy();
});

test('parar uma pasta e sair da conta pedem confirmação', async () => {
  render(<App />);
  await clicar('Configurações');
  await clicar('Parar de enviar DCIM/Camera');
  expect(ponte.esquecerPasta).not.toHaveBeenCalled();
  await clicar('Parar de enviar');
  expect(ponte.esquecerPasta).toHaveBeenCalledWith({ id: 7 });
  expect(screen.queryByRole('dialog')).toBeNull();
  await clicar('Sair da conta');
  expect(ponte.sair).not.toHaveBeenCalled();
  await clicar('Sair');
  expect(ponte.sair).toHaveBeenCalledOnce();
});

test('sem nenhuma pasta, o início leva às configurações', async () => {
  estado = { ...dentro, pastas: [] };
  render(<App />);
  await clicar('Escolher o que enviar');
  expect(screen.getByRole('heading', { name: 'Configurações' })).toBeTruthy();
});

test('ao voltar da conexão, a página reaparece onde estava', async () => {
  render(<App />);
  await clicar('Configurações');
  const rolar = vi.spyOn(window, 'scrollTo');
  Object.defineProperty(window, 'scrollY', { value: 600, configurable: true });
  await clicar(/^Por SSH/);
  expect(rolar).toHaveBeenLastCalledWith(0, 0);
  await clicar('Voltar');
  expect(rolar).toHaveBeenLastCalledWith(0, 600);
  rolar.mockRestore();
});

test('se o app não consegue ler a situação, as configurações avisam', async () => {
  render(<App />);
  await clicar('Configurações');
  ponte.estado.mockRejectedValue({ code: 'erro', message: 'banco indisponível' });
  await userEvent.click(chave('Só no Wi-Fi'));
  expect((await screen.findByRole('alert')).textContent).toBe('banco indisponível');
});
