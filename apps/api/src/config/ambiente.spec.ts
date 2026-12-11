import { describe, expect, it } from '@jest/globals';
import { validarAmbiente } from './ambiente.js';

const valido = {
  DB_HOST: 'db',
  DB_USER: 'u',
  DB_PASSWORD: 'segredo-do-banco',
  DB_NAME: 'n',
  DATA_DIR: '/dados',
};

describe('validarAmbiente', () => {
  it('aplica os padrões e converte números', () => {
    expect(validarAmbiente({ ...valido, DB_PORT: '6000' })).toMatchObject({
      PORT: 3000,
      DB_PORT: 6000,
      LOG_LEVEL: 'info',
    });
  });

  it('lista todas as variáveis obrigatórias que faltam', () => {
    expect(() => validarAmbiente({ ...valido, DB_HOST: undefined, DB_PASSWORD: '' })).toThrow(
      /DB_HOST: obrigatória[\s\S]*DB_PASSWORD: obrigatória/,
    );
  });

  it('não mostra valores de segredos no erro', () => {
    let mensagem = '';
    try {
      validarAmbiente({ ...valido, DATA_DIR: 'relativo' });
    } catch (e) {
      mensagem = String(e);
    }
    expect(mensagem).toContain('DATA_DIR: deve ser um caminho absoluto');
    expect(mensagem).not.toContain('segredo-do-banco');
  });
});
