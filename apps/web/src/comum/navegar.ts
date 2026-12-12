/** Separado para os testes: o jsdom não deixa trocar location. */
export const irPara = (url: string) => location.assign(url);
