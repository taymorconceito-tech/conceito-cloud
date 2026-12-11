import { ErroApp } from '../comum/erros.js';

const RESERVADOS = /^(con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³])$/i;
const PROIBIDOS = /[<>:"/\\|?*\u0000-\u001f\u007f]/;

function problemaNoNome(nome: string): string | null {
  if (nome === '') return 'o nome está vazio';
  if (nome === '.' || nome === '..') return 'este nome é reservado';
  if (!nome.isWellFormed()) return 'o nome tem caracteres inválidos';
  if (PROIBIDOS.test(nome)) return 'o nome não pode ter < > : " / \\ | ? * nem quebras de linha';
  if (/[. ]$/.test(nome)) return 'o nome não pode terminar com ponto ou espaço';
  if (RESERVADOS.test(nome.split('.')[0]!.trimEnd())) return 'este nome é reservado pelo Windows';
  if (nome.length > 255 || Buffer.byteLength(nome) > 255) return 'o nome é longo demais';
  return null;
}

/**
 * Único porteiro de nomes vindos de clientes. O resultado é um componente de caminho seguro
 * (sem separadores nem `..`), em NFC, que o Windows também consegue criar.
 */
export function validarNome(bruto: string): string {
  const nome = bruto.normalize('NFC');
  const problema = problemaNoNome(nome);
  if (problema) throw new ErroApp(400, 'nome_invalido', `Nome inválido: ${problema}`);
  return nome;
}

export function nomeValido(nome: string): boolean {
  return problemaNoNome(nome) === null;
}

/** O Windows não diferencia maiúsculas: `Contrato.pdf` e `contrato.PDF` são o mesmo nome. */
export function chaveDoNome(nome: string): string {
  return nome.normalize('NFC').toLowerCase().normalize('NFC');
}

/** `Nome.pdf` → `Nome (2).pdf`. */
export function nomeNumerado(nome: string, n: number, ehPasta = false): string {
  const ponto = ehPasta ? -1 : nome.lastIndexOf('.');
  const corte = ponto > 0 ? ponto : nome.length;
  const sufixo = ` (${n})${nome.slice(corte)}`;
  let base = nome.slice(0, corte);
  while (Buffer.byteLength(base + sufixo) > 255) base = [...base].slice(0, -1).join('');
  return base + sufixo;
}
