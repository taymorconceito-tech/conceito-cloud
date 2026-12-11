/** Formato único de erro da API (ADR 0005). */
export interface ErroApi {
  code: string;
  message: string;
  details?: unknown;
}

export interface RespostaSaude {
  status: 'ok';
}

export interface UsuarioLogado {
  id: string;
  email: string;
  nome: string;
  papel: 'admin' | 'membro';
}

export interface SessaoResumo {
  id: string;
  criadaEm: string;
  ultimoUso: string;
  navegador: string | null;
  ip: string | null;
  atual: boolean;
}

export interface SenhaAppResumo {
  id: string;
  nome: string;
  criadaEm: string;
  ultimoUso: string | null;
}

/** A senha só aparece aqui, uma vez, na criação. */
export interface SenhaAppCriada extends SenhaAppResumo {
  usuario: string;
  senha: string;
}
