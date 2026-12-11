/** Lê a senha da entrada padrão e imprime a linha EMERGENCIA_SENHA_HASH para o .env. */
import { text } from 'node:stream/consumers';
import argon2 from 'argon2';

const senha = (await text(process.stdin)).replace(/\r?\n$/, '');
if (senha.length < 14) {
  console.error('Use uma senha com pelo menos 14 caracteres');
  process.exit(1);
}
const hash = await argon2.hash(senha);
console.log(`EMERGENCIA_SENHA_HASH=${Buffer.from(hash).toString('base64')}`);
