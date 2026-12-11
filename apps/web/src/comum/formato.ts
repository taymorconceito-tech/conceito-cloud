const numero = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 1 });
const data = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' });

export function tamanho(bytes: number): string {
  const unidades = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (bytes >= 1024 && i < unidades.length - 1) {
    bytes /= 1024;
    i++;
  }
  return `${numero.format(bytes)} ${unidades[i]}`;
}

export const dataHora = (iso: string) => data.format(new Date(iso));

export const contar = (n: number, um: string, varios: string) => `${n} ${n === 1 ? um : varios}`;
