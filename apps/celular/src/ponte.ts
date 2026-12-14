import { registerPlugin } from '@capacitor/core';

export type Permissao = 'arquivos' | 'localizacao' | 'avisos' | 'bateria';
export type Quando = 'parado' | 'carregando' | 'sempre';

export interface PastaEnviada {
  id: number;
  caminho: string;
  destino: string;
  subpastas: boolean;
}

/** O que o Android não tem para informar não vem. */
export interface EstadoDoApp {
  conta?: { modo: 'ssh' | 'https'; servidor: string; email: string };
  bloqueio?: string;
  regras: { quando: Quando; soWifi: boolean };
  permissoes: Record<Permissao, boolean>;
  wifi: boolean;
  pastas: PastaEnviada[];
  enviados: number;
  pendentes: number;
  erros: number;
  /** Já apagados do celular; estão só na nuvem. */
  liberados: number;
  bytesEnviados: number;
  /** Sem `meses`, a limpeza automática está desligada. */
  limpeza: { meses?: number; exigirBackup: boolean; situacao?: string; situacaoEm?: number };
  situacao?: string;
  situacaoEm?: number;
  andamento?: { nome: string; feito: number; total: number; faltam: number };
}

export interface LinhaDoHistorico {
  caminho: string;
  enviadoEm?: number;
  liberadoEm?: number;
  erro?: string;
}

export interface DadosDoHistorico {
  enviados: LinhaDoHistorico[];
  erros: LinhaDoHistorico[];
  liberados: LinhaDoHistorico[];
}

/** A parte nativa: android/app/src/main/java/cloud/conceito/celular/ConceitoPlugin.kt. */
export interface Ponte {
  estado(): Promise<EstadoDoApp>;
  /** Com `google`, abre o navegador e espera a pessoa escolher a conta. */
  entrar(
    d: { modo: 'ssh' | 'https'; servidor: string } & (
      { google: true } | { email: string; senha: string }
    ),
  ): Promise<{ nome: string }>;
  cancelarEntrada(): Promise<void>;
  sair(): Promise<void>;
  listarPastas(d: { caminho: string }): Promise<{ arquivos: number; pastas: string[] }>;
  espacos(): Promise<{ espacos: { id: string; tipo: 'empresa' | 'pessoal'; nome: string }[] }>;
  incluirPasta(d: {
    caminho: string;
    espacoId: string;
    destino: string;
    subpastas: boolean;
  }): Promise<void>;
  esquecerPasta(d: { id: number }): Promise<void>;
  definirRegras(d: { quando: Quando; soWifi: boolean }): Promise<void>;
  enviarAgora(d: { dadosMoveis: boolean }): Promise<void>;
  definirLimpeza(d: { meses?: number; exigirBackup: boolean }): Promise<void>;
  /** Só apaga do celular, e só o que está conferido na nuvem. */
  limparAgora(d: { confirmacao: string }): Promise<void>;
  historico(): Promise<DadosDoHistorico>;
  pedirPermissao(d: { qual: Permissao }): Promise<void>;
}

export const ponte = registerPlugin<Ponte>('Conceito');

export interface ErroDaPonte {
  code?: string;
  message: string;
  data?: { comando?: string };
}

export const comoErro = (e: unknown): ErroDaPonte =>
  e && typeof e === 'object' && 'message' in e
    ? (e as ErroDaPonte)
    : { message: 'Algo deu errado. Tente de novo' };
