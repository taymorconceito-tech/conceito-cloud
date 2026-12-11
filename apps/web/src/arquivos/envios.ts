import type { Item } from '@conceito/shared';
import { useSyncExternalStore } from 'react';
import { DetailedError, Upload } from 'tus-js-client';
import { api, CABECALHO_CSRF, ErroDaApi } from '../comum/api';

export interface Envio {
  id: number;
  nome: string;
  total: number;
  enviado: number;
  estado: 'espera' | 'enviando' | 'pausado' | 'pronto' | 'erro';
  erro?: string;
}

interface Interno {
  envio: Envio;
  upload: Upload;
  aoTerminar: () => void;
}

const PEDACO = 50 * 1024 * 1024;
const SIMULTANEOS = 2;

/** Fila fora do React: os envios continuam enquanto a pessoa navega pelas pastas. */
class FilaDeEnvios {
  private itens: Interno[] = [];
  private foto: Envio[] = [];
  private readonly ouvintes = new Set<() => void>();
  private proximoId = 1;

  readonly assinar = (fn: () => void) => {
    this.ouvintes.add(fn);
    return () => this.ouvintes.delete(fn);
  };
  readonly ler = () => this.foto;

  private avisar() {
    this.foto = this.itens.map((i) => i.envio);
    for (const o of this.ouvintes) o();
  }

  private mudar(i: Interno, m: Partial<Envio>) {
    i.envio = { ...i.envio, ...m };
    this.avisar();
  }

  adicionar(
    arquivo: File,
    destino: { espacoId: string; pastaId: string | null },
    aoTerminar: () => void,
  ) {
    const i = {} as Interno;
    i.aoTerminar = aoTerminar;
    i.envio = {
      id: this.proximoId++,
      nome: arquivo.name,
      total: arquivo.size,
      enviado: 0,
      estado: 'espera',
    };
    i.upload = new Upload(arquivo, {
      endpoint: '/api/v1/uploads',
      headers: CABECALHO_CSRF,
      chunkSize: PEDACO,
      retryDelays: [0, 2000, 5000, 15000, 30000],
      removeFingerprintOnSuccess: true,
      // O mesmo arquivo em outra pasta é outro envio.
      fingerprint: async (f) =>
        ['conceito', destino.espacoId, destino.pastaId, f.name, f.size, f.lastModified].join('|'),
      metadata: {
        espacoId: destino.espacoId,
        ...(destino.pastaId && { pastaId: destino.pastaId }),
        nome: arquivo.name,
        mtime: String(arquivo.lastModified),
      },
      onShouldRetry: (e) => {
        const s = e.originalResponse?.getStatus() ?? 0;
        return s === 0 || s === 409 || s === 423 || s === 429 || s === 502 || s === 503;
      },
      onProgress: (enviado) => this.mudar(i, { enviado }),
      onSuccess: () => {
        this.mudar(i, { estado: 'pronto', enviado: i.envio.total });
        i.aoTerminar();
        this.andar();
      },
      onError: (e) => {
        this.mudar(i, { estado: 'erro', erro: explicar(e) });
        this.andar();
      },
    });
    this.itens.push(i);
    this.avisar();
    this.andar();
  }

  private andar() {
    const ativos = this.itens.filter((i) => i.envio.estado === 'enviando').length;
    for (const i of this.itens
      .filter((x) => x.envio.estado === 'espera')
      .slice(0, Math.max(0, SIMULTANEOS - ativos))) {
      this.mudar(i, { estado: 'enviando' });
      void this.iniciar(i);
    }
  }

  private async iniciar(i: Interno) {
    // Retoma um envio interrompido, inclusive depois de fechar o navegador.
    const anteriores = await i.upload.findPreviousUploads().catch(() => []);
    if (anteriores[0]) i.upload.resumeFromPreviousUpload(anteriores[0]);
    if (i.envio.estado === 'enviando') i.upload.start();
  }

  private achar = (id: number) => this.itens.find((i) => i.envio.id === id);

  pausar(id: number) {
    const i = this.achar(id);
    if (!i) return;
    void i.upload.abort();
    this.mudar(i, { estado: 'pausado' });
    this.andar();
  }

  /** Serve também para tentar de novo depois de um erro. */
  retomar(id: number) {
    const i = this.achar(id);
    if (!i) return;
    this.mudar(i, { estado: 'espera', erro: undefined });
    this.andar();
  }

  cancelar(id: number) {
    const i = this.achar(id);
    if (!i) return;
    if (i.envio.estado !== 'pronto') void i.upload.abort(true).catch(() => {});
    this.itens = this.itens.filter((x) => x !== i);
    this.avisar();
    this.andar();
  }

  limparProntos() {
    this.itens = this.itens.filter((i) => i.envio.estado !== 'pronto');
    this.avisar();
  }
}

function explicar(e: Error | DetailedError): string {
  const resposta = e instanceof DetailedError ? e.originalResponse : null;
  if (!resposta) return 'A conexão caiu. Tente de novo para continuar de onde parou';
  try {
    return (JSON.parse(resposta.getBody()) as { message: string }).message;
  } catch {
    return 'O servidor recusou o envio';
  }
}

export const fila = new FilaDeEnvios();
export const useEnvios = () => useSyncExternalStore(fila.assinar, fila.ler);

// ---------- pastas arrastadas ----------

export interface ArquivoSolto {
  arquivo: File;
  /** Pastas até o arquivo, relativas ao que foi solto. */
  pastas: string[];
}

/** Precisa ser chamada dentro do evento `drop`: depois dele o navegador esvazia a lista. */
export async function lerSoltos(dados: DataTransfer): Promise<ArquivoSolto[]> {
  const entradas = [...dados.items]
    .filter((i) => i.kind === 'file')
    .map((i) => ({ entrada: i.webkitGetAsEntry?.() ?? null, arquivo: i.getAsFile() }));
  const saida: ArquivoSolto[] = [];
  const visitar = async (e: FileSystemEntry, pastas: string[]): Promise<void> => {
    if (e.isFile) {
      const arquivo = await new Promise<File>((ok, falha) =>
        (e as FileSystemFileEntry).file(ok, falha),
      );
      saida.push({ arquivo, pastas });
      return;
    }
    const leitor = (e as FileSystemDirectoryEntry).createReader();
    for (;;) {
      // Cada leitura devolve no máximo 100 itens.
      const lote = await new Promise<FileSystemEntry[]>((ok, falha) =>
        leitor.readEntries(ok, falha),
      );
      if (!lote.length) break;
      for (const f of lote) await visitar(f, [...pastas, e.name]);
    }
  };
  for (const { entrada, arquivo } of entradas) {
    if (entrada) await visitar(entrada, []);
    else if (arquivo) saida.push({ arquivo, pastas: [] });
  }
  return saida;
}

/** Cria as pastas que faltam e coloca tudo na fila. */
export async function enviarSoltos(
  soltos: ArquivoSolto[],
  destino: { espacoId: string; pastaId: string | null },
  aoTerminar: () => void,
): Promise<void> {
  const criadas = new Map<string, string | null>([['', destino.pastaId]]);
  for (const { arquivo, pastas } of soltos) {
    let chave = '';
    for (const nome of pastas) {
      const pai = criadas.get(chave) ?? null;
      chave += `/${nome}`;
      if (!criadas.has(chave)) {
        criadas.set(chave, await garantirPasta(destino.espacoId, pai, nome));
        aoTerminar();
      }
    }
    fila.adicionar(
      arquivo,
      { espacoId: destino.espacoId, pastaId: criadas.get(chave) ?? null },
      aoTerminar,
    );
  }
}

async function garantirPasta(
  espacoId: string,
  pastaId: string | null,
  nome: string,
): Promise<string> {
  try {
    const p = await api<Item>(`/espacos/${espacoId}/pastas`, {
      metodo: 'POST',
      corpo: { nome, pastaId },
    });
    return p.id;
  } catch (e) {
    const existente =
      e instanceof ErroDaApi && e.code === 'nome_existe'
        ? (e.details as { existente?: Pick<Item, 'id' | 'tipo'> } | undefined)?.existente
        : undefined;
    if (existente?.tipo === 'pasta') return existente.id;
    throw e;
  }
}
