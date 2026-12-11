/**
 * Autoriza um e-mail a entrar na nuvem.
 *   criar <email> "<nome>" [--admin]
 *   desvincular <email>      esquece a conta Google do 1º login
 */
import 'reflect-metadata';
import { DataSource } from 'typeorm';
import { UsuariosService } from '../acesso/usuarios.service.js';
import { opcoesDoBanco } from '../banco/opcoes.js';
import { validarAmbiente } from '../config/ambiente.js';

const admin = process.argv.includes('--admin');
const [acao, email, nome] = process.argv.slice(2).filter((a) => a !== '--admin');
const uso = 'Uso: usuario criar <email> "<nome>" [--admin] | usuario desvincular <email>';

const banco = await new DataSource(opcoesDoBanco(validarAmbiente(process.env))).initialize();
try {
  const usuarios = new UsuariosService(banco);
  if (acao === 'criar' && email && nome) {
    const u = await usuarios.criar({ email, nome, papel: admin ? 'admin' : 'membro' });
    console.log(`Autorizado: ${u.email} (${u.papel})`);
  } else if (acao === 'desvincular' && email) {
    if (!(await usuarios.desvincularFirebase(email))) throw new Error('E-mail não encontrado');
    console.log('Pronto: o próximo login vincula a conta de novo');
  } else {
    throw new Error(uso);
  }
} catch (e) {
  console.error(e instanceof Error ? e.message : e);
  process.exitCode = 1;
} finally {
  await banco.destroy();
}
