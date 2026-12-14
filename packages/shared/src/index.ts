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

/** Vale uma vez, por dois minutos, e só para o programa que começou o pedido. */
export interface CodigoDoComputador {
  codigo: string;
}

export interface EspacoResumo {
  id: string;
  tipo: 'empresa' | 'pessoal';
  nome: string;
}

export interface UsoDoDisco {
  total: number;
  livre: number;
  /** Passou de 85% de uso. */
  alerta: boolean;
}

/** Datas em ISO; nulas se nunca houve. */
export interface SituacaoDoBackup {
  ligado: boolean;
  destino: 'disco' | 'servidor' | null;
  /** Do último que deu certo. O que foi enviado antes do início está nele. */
  inicio: string | null;
  fim: string | null;
  /** A última tentativa não deu certo. */
  falhou: boolean;
  /** Ligado e feito há menos de 48 horas. */
  emDia: boolean;
  /** O relógio do servidor. */
  agora: string;
}

export interface Item {
  id: string;
  /** Nulo na raiz do espaço. */
  pastaId: string | null;
  nome: string;
  tipo: 'arquivo' | 'pasta';
  tamanho: number;
  etag: string;
  mtime: string;
}

export interface Trilha {
  id: string;
  nome: string;
}

export interface PaginaDeItens {
  trilha: Trilha[];
  itens: Item[];
  proximo: string | null;
}

export interface ItemEncontrado extends Item {
  espacoId: string;
  caminho: string;
}

export interface VersaoResumo {
  id: string;
  numero: number;
  tamanho: number;
  mtime: string;
  /** Quando esta versão foi substituída. */
  guardadaEm: string;
}

export interface ItemDaLixeira {
  id: string;
  espacoId: string;
  nome: string;
  tipo: 'arquivo' | 'pasta';
  tamanho: number;
  caminhoOriginal: string;
  excluidoEm: string;
}

export interface MudancaResumo {
  seq: number;
  espacoId: string;
  itemId: string;
  tipo: 'create' | 'update' | 'move' | 'delete' | 'restore';
  caminho: string;
  etag: string | null;
  quando: string;
}

export interface PaginaDeMudancas {
  mudancas: MudancaResumo[];
  posicao: number;
  temMais: boolean;
  /** Muda quando a nuvem é restaurada de um backup: o que o cliente sabia dela não vale mais. */
  geracao: string;
}

export interface LinkResumo {
  id: string;
  nome: string;
  criadoEm: string;
  expiraEm: string;
  comSenha: boolean;
  downloads: number;
}

/** O endereço só aparece aqui, uma vez, na criação. */
export interface LinkCriado extends LinkResumo {
  url: string;
}
