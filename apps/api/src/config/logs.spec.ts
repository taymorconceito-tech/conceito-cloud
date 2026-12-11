import { describe, expect, it } from '@jest/globals';
import { urlSemSegredos } from './logs.js';

describe('urlSemSegredos', () => {
  it.each([
    ['/s/abc123', '/s/***'],
    ['/s/abc123/baixar?senha=x', '/s/***/baixar'],
    ['/api/v1/nodes?q=contrato', '/api/v1/nodes'],
  ])('%s vira %s', (entrada, saida) => {
    expect(urlSemSegredos(entrada)).toBe(saida);
  });
});
