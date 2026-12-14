import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { abrir, Falha, item, simularApi } from '../apoio-teste';
import { fila } from '../arquivos/envios';

const pagina = (itens: object[], trilha: object[] = [], proximo: string | null = null) => ({
  trilha,
  itens,
  proximo,
});

it('navega para dentro de uma pasta e volta pelo caminho', async () => {
  const pasta = item('Contratos', { tipo: 'pasta' });
  let dentro = false;
  simularApi({
    'GET /espacos/e1/itens': () =>
      dentro
        ? pagina([item('a.pdf')], [{ id: 'Contratos', nome: 'Contratos' }])
        : pagina([pasta, item('b.zip')]),
  });
  abrir();
  await screen.findByText('b.zip');
  dentro = true;
  await userEvent.click(screen.getByText('Contratos'));
  await screen.findByText('a.pdf');
  dentro = false;
  const caminho = screen.getByRole('navigation', { name: 'Caminho' });
  await userEvent.click(within(caminho).getByRole('link', { name: 'Empresa' }));
  expect(await screen.findByText('b.zip')).toBeTruthy();
});

it('carrega a próxima página da lista', async () => {
  let chamadas = 0;
  simularApi({
    'GET /espacos/e1/itens': () =>
      chamadas++ ? pagina([item('2.txt')]) : pagina([item('1.txt')], [], 'cursor'),
  });
  abrir();
  await userEvent.click(await screen.findByRole('button', { name: 'Mostrar mais' }));
  expect(await screen.findByText('2.txt')).toBeTruthy();
  expect(screen.getByText('1.txt')).toBeTruthy();
});

it('ao renomear para um nome ocupado, mostra o erro e preenche a sugestão', async () => {
  const pedidos = simularApi({
    'GET /espacos/e1/itens': pagina([item('a.txt')]),
    'PATCH /itens/a.txt': (c: unknown) =>
      (c as { nome: string }).nome === 'b.txt'
        ? new Falha(409, {
            code: 'nome_existe',
            message: 'Já existe',
            details: { sugestao: 'b (2).txt' },
          })
        : item('b (2).txt'),
  });
  abrir();
  await screen.findByText('a.txt');
  await userEvent.click(screen.getByRole('button', { name: 'Renomear' }));
  const campo = screen.getByLabelText<HTMLInputElement>('Nome');
  await userEvent.clear(campo);
  await userEvent.type(campo, 'b.txt');
  const janela = screen.getByRole('dialog');
  await userEvent.click(within(janela).getByRole('button', { name: 'Renomear' }));
  await waitFor(() => expect(campo.value).toBe('b (2).txt'));
  await userEvent.click(within(janela).getByRole('button', { name: 'Renomear' }));
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  expect(pedidos.filter((p) => p.rota.startsWith('PATCH'))).toHaveLength(2);
});

it('exclui os selecionados e continua se um falhar', async () => {
  const pedidos = simularApi({
    'GET /espacos/e1/itens': pagina([item('a.txt'), item('b.txt'), item('c.txt')]),
    'DELETE /itens/a.txt': new Falha(409, { code: 'x', message: 'Não deu' }),
    'DELETE /itens/b.txt': undefined,
  });
  abrir();
  await userEvent.click(await screen.findByLabelText('Selecionar a.txt'));
  await userEvent.click(screen.getByLabelText('Selecionar b.txt'));
  const barra = screen.getByRole('toolbar');
  await userEvent.click(within(barra).getByRole('button', { name: 'Excluir' }));
  await screen.findByText('Não deu');
  expect(pedidos.filter((p) => p.rota.startsWith('DELETE')).map((p) => p.rota)).toEqual([
    'DELETE /itens/a.txt',
    'DELETE /itens/b.txt',
  ]);
});

it('move para outra pasta, sem oferecer a própria como destino', async () => {
  const pedidos = simularApi({
    'GET /espacos/e1/itens': pagina([
      item('X', { tipo: 'pasta' }),
      item('Destino', { tipo: 'pasta' }),
    ]),
    'PATCH /itens/X': item('X'),
  });
  abrir();
  await userEvent.click(await screen.findByLabelText('Selecionar X'));
  const barra = screen.getByRole('toolbar');
  await userEvent.click(within(barra).getByRole('button', { name: 'Mover' }));
  const janela = screen.getByRole('dialog');
  expect(within(janela).queryByRole('button', { name: 'X' })).toBeNull();
  await userEvent.click(await within(janela).findByRole('button', { name: 'Destino' }));
  const botao = within(janela).getByRole('button', { name: 'Mover para cá' });
  await waitFor(() => expect(botao.hasAttribute('disabled')).toBe(false));
  await userEvent.click(botao);
  await waitFor(() =>
    expect(pedidos.find((p) => p.rota === 'PATCH /itens/X')?.corpo).toEqual({
      local: { espacoId: 'e1', pastaId: 'Destino' },
    }),
  );
});

it('soltar arquivos coloca na fila com a pasta certa', async () => {
  const adicionar = vi.spyOn(fila, 'adicionar').mockImplementation(() => {});
  simularApi({});
  abrir('/e/e1/pasta9');
  simularApi({ 'GET /espacos/e1/itens': pagina([]) });
  const vazio = await screen.findByText(/Esta pasta está vazia/);
  const arquivo = new File(['x'], 'foto.jpg');
  const dataTransfer = {
    types: ['Files'],
    items: [{ kind: 'file', getAsFile: () => arquivo, webkitGetAsEntry: () => null }],
  };
  fireEvent.dragOver(vazio, { dataTransfer });
  fireEvent.drop(vazio, { dataTransfer });
  await waitFor(() =>
    expect(adicionar).toHaveBeenCalledWith(
      arquivo,
      { espacoId: 'e1', pastaId: 'pasta9' },
      expect.any(Function),
    ),
  );
});

it('restaura uma versão', async () => {
  const pedidos = simularApi({
    'GET /espacos/e1/itens': pagina([item('a.txt')]),
    'GET /itens/a.txt/versoes': [
      {
        id: 'v1',
        numero: 1,
        tamanho: 10,
        mtime: '2026-12-01T00:00:00Z',
        guardadaEm: '2026-12-02T00:00:00Z',
      },
    ],
    'POST /itens/a.txt/versoes/v1/restaurar': item('a.txt'),
  });
  abrir();
  await screen.findByText('a.txt');
  await userEvent.click(screen.getByRole('button', { name: 'Versões' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Restaurar' }));
  expect(await screen.findByText(/Versão restaurada/)).toBeTruthy();
  expect(pedidos.some((p) => p.rota.endsWith('/restaurar'))).toBe(true);
});

it('apagar da lixeira pede confirmação', async () => {
  const pedidos = simularApi({
    'GET /lixeira': [
      {
        id: 'l1',
        espacoId: 'e1',
        nome: 'velho.txt',
        tipo: 'arquivo',
        tamanho: 1,
        caminhoOriginal: 'velho.txt',
        excluidoEm: '2026-12-01T00:00:00Z',
      },
    ],
    'DELETE /lixeira/l1': undefined,
  });
  abrir('/lixeira');
  await userEvent.click(await screen.findByRole('button', { name: 'Apagar' }));
  expect(pedidos.some((p) => p.rota.startsWith('DELETE'))).toBe(false);
  await userEvent.click(screen.getByRole('button', { name: 'Apagar para sempre' }));
  expect(await screen.findByText('Apagado para sempre')).toBeTruthy();
});

it('a senha de app aparece uma vez só', async () => {
  simularApi({
    'GET /auth/senhas-app': [],
    'GET /links': [],
    'GET /auth/sessoes': [],
    'GET /disco': { total: 100, livre: 5, alerta: true },
    'GET /backup': { ligado: true, destino: 'servidor', fim: '2026-12-01T00:00:00Z', emDia: false },
    'POST /auth/senhas-app': {
      id: 's1',
      nome: 'PC',
      criadaEm: '2026-12-01T00:00:00Z',
      ultimoUso: null,
      usuario: 'ana@exemplo.com',
      senha: 'abcd-segredo',
    },
  });
  abrir('/configuracoes');
  expect(await screen.findByText(/quase cheio/)).toBeTruthy();
  expect(await screen.findByText(/em outro servidor.*problema com o backup/)).toBeTruthy();
  await userEvent.type(screen.getByLabelText('Nome do aparelho'), 'PC');
  await userEvent.click(screen.getByRole('button', { name: 'Criar senha' }));
  expect(await screen.findByText('abcd-segredo')).toBeTruthy();
  await userEvent.click(screen.getByRole('button', { name: 'Fechar' }));
  expect(screen.queryByText('abcd-segredo')).toBeNull();
});

const link = {
  id: 'l1',
  nome: 'a.pdf',
  criadoEm: '2026-12-01T00:00:00Z',
  expiraEm: '2026-12-04T00:00:00Z',
  comSenha: true,
  downloads: 1,
};

it('cria um link com prazo e senha e mostra o endereço completo', async () => {
  const pedidos = simularApi({
    'GET /espacos/e1/itens': pagina([item('a.pdf')]),
    'POST /itens/a.pdf/links': { ...link, url: '/s/abc' },
  });
  abrir();
  await screen.findByText('a.pdf');
  await userEvent.click(screen.getByRole('button', { name: 'Criar link' }));
  const janela = within(screen.getByRole('dialog'));
  await userEvent.selectOptions(janela.getByLabelText('Vale por'), '3 dias');
  await userEvent.type(janela.getByLabelText('Senha (opcional)'), 'segredo');
  await userEvent.click(janela.getByRole('button', { name: 'Criar link' }));
  expect(await janela.findByText(`${location.origin}/s/abc`)).toBeTruthy();
  // Em localhost, e sem endereço público no servidor, o link não serve a quem é de fora.
  expect(janela.getByRole('alert').textContent).toContain('só abre neste computador');
  expect(pedidos.at(-1)!.corpo).toEqual({ horas: 72, senha: 'segredo' });
});

it('sem senha, não manda senha vazia', async () => {
  const pedidos = simularApi({
    'GET /espacos/e1/itens': pagina([item('a.pdf')]),
    'POST /itens/a.pdf/links': { ...link, url: 'https://n.ts.net:8443/s/abc' },
  });
  abrir();
  await screen.findByText('a.pdf');
  await userEvent.click(screen.getByRole('button', { name: 'Criar link' }));
  const janela = within(screen.getByRole('dialog'));
  await userEvent.click(janela.getByRole('button', { name: 'Criar link' }));
  expect(await janela.findByText('https://n.ts.net:8443/s/abc')).toBeTruthy();
  expect(janela.queryByRole('alert')).toBeNull();
  expect(pedidos.at(-1)!.corpo).toEqual({ horas: 24 });
});

it('cancela um link ativo', async () => {
  let ativos = [link];
  simularApi({
    'GET /auth/senhas-app': [],
    'GET /auth/sessoes': [],
    'GET /disco': { total: 100, livre: 50, alerta: false },
    'GET /backup': { ligado: false },
    'GET /links': () => ativos,
    'DELETE /links/l1': () => {
      ativos = [];
      return undefined;
    },
  });
  abrir('/configuracoes');
  await userEvent.click(await screen.findByRole('button', { name: 'Cancelar o link de a.pdf' }));
  expect(await screen.findByText(/^Nenhum\. Para criar um/)).toBeTruthy();
  expect(screen.getByText(/^Backup desligado/)).toBeTruthy();
});
