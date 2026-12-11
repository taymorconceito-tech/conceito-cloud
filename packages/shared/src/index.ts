/** Formato único de erro da API (ADR 0005). */
export interface ErroApi {
  code: string;
  message: string;
  details?: unknown;
}

export interface RespostaSaude {
  status: 'ok';
}
