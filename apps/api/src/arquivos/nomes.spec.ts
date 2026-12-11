import { describe, expect, it } from '@jest/globals';
import { chaveDoNome, nomeNumerado, validarNome } from './nomes.js';

describe('validarNome', () => {
  it.each([
    'contrato.pdf',
    'Relatório 2026 — versão final.docx',
    'férias 🏖️.jpg',
    '.gitignore',
    'console.log',
    'com10.txt',
    '..a',
    'a'.repeat(255),
  ])('aceita %s', (n) => expect(validarNome(n)).toBe(n.normalize('NFC')));

  it.each([
    ['vazio', ''],
    ['ponto', '.'],
    ['pasta acima', '..'],
    ['barra', 'a/b'],
    ['caminho para fora', '../../etc/passwd'],
    ['barra invertida', '..\\x'],
    ['dois-pontos', 'a:b'],
    ['asterisco', 'a*'],
    ['byte nulo', 'a\0.txt'],
    ['quebra de linha', 'a\nb'],
    ['ponto no fim', 'nome.'],
    ['espaço no fim', 'nome '],
    ['reservado', 'CON'],
    ['reservado com extensão', 'nul.tar.gz'],
    ['reservado com espaço', 'aux .txt'],
    ['reservado numerado', 'LPT1.doc'],
    ['longo demais', 'a'.repeat(256)],
    ['longo demais em bytes', 'ã'.repeat(128)],
    ['surrogate solto', 'a\ud800'],
  ])('recusa %s', (_, n) => {
    expect(() => validarNome(n)).toThrow(/Nome inválido/);
  });

  it('normaliza para NFC', () => {
    expect(validarNome('ação.txt'.normalize('NFD'))).toBe('ação.txt');
  });
});

it('a chave ignora maiúsculas e a forma Unicode', () => {
  expect(chaveDoNome('AÇÃO.TXT')).toBe(chaveDoNome('ação.txt'.normalize('NFD')));
});

it('numera antes da extensão e respeita o limite de tamanho', () => {
  expect(nomeNumerado('a.tar.gz', 2)).toBe('a.tar (2).gz');
  expect(nomeNumerado('.env', 2)).toBe('.env (2)');
  expect(nomeNumerado('v1.2', 2, true)).toBe('v1.2 (2)');
  expect(Buffer.byteLength(nomeNumerado('ã'.repeat(125) + '.txt', 10))).toBeLessThanOrEqual(255);
});
