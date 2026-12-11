/** Escapa texto para XML e tira os caracteres que o XML 1.0 não aceita nem escapados. */
export function esc(v: string): string {
  return v
    .replace(/[^\t\n\r\u{20}-\u{d7ff}\u{e000}-\u{fffd}\u{10000}-\u{10ffff}]/gu, '')
    .replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);
}

export const CABECALHO_XML = '<?xml version="1.0" encoding="utf-8"?>\n';

/**
 * Propriedades pedidas num PROPPATCH: `{ ns, nome, valor }`. Não é um leitor de XML completo:
 * cobre o que os clientes mandam (elementos simples dentro de `prop`). Nunca expande entidades.
 */
export function lerProppatch(xml: string): { ns: string; nome: string; valor: string }[] {
  const prefixos = new Map<string, string>();
  for (const m of xml.matchAll(/\sxmlns(?::([\w.-]+))?\s*=\s*(?:"([^"]*)"|'([^']*)')/g)) {
    prefixos.set(m[1] ?? '', m[2] ?? m[3] ?? '');
  }
  const saida: { ns: string; nome: string; valor: string }[] = [];
  for (const bloco of xml.matchAll(
    /<(?:[\w.-]+:)?prop(?:\s[^>]*)?>([\s\S]*?)<\/(?:[\w.-]+:)?prop>/g,
  )) {
    const elementos =
      /<(?:([\w.-]+):)?([\w.-]+)(?:\s[^>]*)?(?:\/>|>([^<]*)<\/(?:[\w.-]+:)?[\w.-]+>)/g;
    for (const e of bloco[1]!.matchAll(elementos)) {
      saida.push({ ns: prefixos.get(e[1] ?? '') ?? '', nome: e[2]!, valor: (e[3] ?? '').trim() });
    }
  }
  return saida;
}
