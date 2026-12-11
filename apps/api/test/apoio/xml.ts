/** Confere se as etiquetas abrem e fecham em ordem e se não sobrou `&` ou `<` sem escape. */
export function xmlValido(xml: string): boolean {
  const pilha: string[] = [];
  const corpo = xml.replace(/^<\?xml[^>]*\?>\s*/, '');
  const resto = corpo.replace(
    /<(\/?)([A-Za-z_][\w.:-]*)((?:\s+[\w.:-]+="[^"<]*")*)\s*(\/?)>/g,
    (_, fecha: string, nome: string, _a: string, vazia: string) => {
      if (fecha) {
        if (pilha.pop() !== nome) pilha.push('!');
      } else if (!vazia) pilha.push(nome);
      return '';
    },
  );
  return pilha.length === 0 && !/[<>]|&(?!(?:amp|lt|gt|quot|apos|#\d+);)/.test(resto);
}
