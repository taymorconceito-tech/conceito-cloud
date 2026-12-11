import { randomUUID } from 'node:crypto';

export interface Bloqueio {
  token: string;
  caminho: string;
  dono: string;
  usuarioId: string;
  infinito: boolean;
  expira: number;
}

const MAXIMO = 3600;

/**
 * Bloqueios do WebDAV, em memória (ADR 0005). Servem para o Office e o Windows não salvarem um
 * por cima do outro. Se o servidor reinicia eles somem, o que é seguro: só deixam de avisar.
 */
export class Bloqueios {
  private readonly porToken = new Map<string, Bloqueio>();

  private ativos(): Bloqueio[] {
    for (const b of this.porToken.values()) {
      if (b.expira <= Date.now()) this.porToken.delete(b.token);
    }
    return [...this.porToken.values()];
  }

  /** Bloqueios que valem para o caminho: nele, acima (se infinitos) e, se pedido, abaixo. */
  sobre(caminho: string, comFilhos = false): Bloqueio[] {
    return this.ativos().filter(
      (b) =>
        b.caminho === caminho ||
        (b.infinito && caminho.startsWith(`${b.caminho}/`)) ||
        (comFilhos && b.caminho.startsWith(`${caminho}/`)),
    );
  }

  /** Verdadeiro se algum bloqueio impede quem apresentou estes tokens. */
  impede(caminho: string, tokens: string[], usuarioId: string, comFilhos = false): boolean {
    return this.sobre(caminho, comFilhos).some(
      (b) => b.usuarioId !== usuarioId || !tokens.includes(b.token),
    );
  }

  criar(dados: Omit<Bloqueio, 'token' | 'expira'>, segundos: number): Bloqueio {
    const b = { ...dados, token: `opaquelocktoken:${randomUUID()}`, expira: ate(segundos) };
    this.porToken.set(b.token, b);
    return b;
  }

  renovar(tokens: string[], usuarioId: string, segundos: number): Bloqueio | null {
    const b = this.ativos().find((x) => tokens.includes(x.token) && x.usuarioId === usuarioId);
    if (b) b.expira = ate(segundos);
    return b ?? null;
  }

  soltar(token: string, usuarioId: string): boolean {
    return this.porToken.get(token)?.usuarioId === usuarioId && this.porToken.delete(token);
  }

  /** O item saiu deste caminho: os bloqueios dele não fazem mais sentido. */
  esquecer(caminho: string): void {
    for (const b of this.ativos()) {
      if (b.caminho === caminho || b.caminho.startsWith(`${caminho}/`)) {
        this.porToken.delete(b.token);
      }
    }
  }
}

const ate = (segundos: number) => Date.now() + Math.min(segundos, MAXIMO) * 1000;

/** `Second-3600`, `Infinite, Second-4100000000` ou ausente. */
export function lerPrazo(cabecalho?: string): number {
  const s = Number(/Second-(\d+)/i.exec(cabecalho ?? '')?.[1] ?? MAXIMO);
  return Math.max(1, Math.min(s, MAXIMO));
}

export const lerTokens = (...cabecalhos: (string | undefined)[]): string[] =>
  cabecalhos.flatMap((c) =>
    [...(c ?? '').matchAll(/<(opaquelocktoken:[^>]+)>/g)].map((m) => m[1]!),
  );
