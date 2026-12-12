import type { ErroApi } from '@conceito/shared';

export const CABECALHO_CSRF = { 'X-Conceito-CSRF': '1' };

export class ErroDaApi extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details?: unknown,
  ) {
    super(message);
  }
}

/** Avisada quando a sessão acaba, para a interface voltar ao login. */
let aoPerderSessao = () => {};
export const definirAoPerderSessao = (fn: () => void) => {
  aoPerderSessao = fn;
};

/** Pelo túnel SSH do programa do Windows, a nuvem aparece como se estivesse neste computador. */
export const peloTunel = () => location.hostname === 'localhost';

export async function api<T = void>(
  caminho: string,
  opcoes: { metodo?: string; corpo?: unknown } = {},
): Promise<T> {
  const { metodo = 'GET', corpo } = opcoes;
  let r: Response;
  try {
    r = await fetch(`/api/v1${caminho}`, {
      method: metodo,
      headers: {
        ...CABECALHO_CSRF,
        ...(corpo !== undefined && { 'Content-Type': 'application/json' }),
      },
      body: corpo === undefined ? undefined : JSON.stringify(corpo),
    });
  } catch {
    throw new ErroDaApi(
      0,
      'sem_conexao',
      peloTunel()
        ? 'Sem conexão com a nuvem. O programa da Conceito Cloud está aberto neste computador?'
        : 'Sem conexão com a nuvem. O Tailscale está ligado?',
    );
  }
  if (r.ok) return (r.status === 204 ? undefined : await r.json()) as T;
  const erro = (await r.json().catch(() => null)) as ErroApi | null;
  if (r.status === 401 && erro?.code === 'nao_autenticado') aoPerderSessao();
  throw new ErroDaApi(
    r.status,
    erro?.code ?? 'desconhecido',
    erro?.message ?? 'O servidor não respondeu como esperado',
    erro?.details,
  );
}

export const mensagemDe = (e: unknown) => (e instanceof Error ? e.message : 'Algo deu errado');

export const urlConteudo = (id: string, abrir = false) =>
  `/api/v1/itens/${id}/conteudo${abrir ? '?abrir=1' : ''}`;

/** O navegador baixa com o cookie da sessão, com barra de progresso própria dele. */
export function baixar(url: string): void {
  const a = document.createElement('a');
  a.href = url;
  a.download = '';
  a.click();
}
