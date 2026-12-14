// Sobe a api compilada, com banco e pasta descartáveis e duas contas prontas, para os testes do
// programa de sincronização. Imprime uma linha JSON quando está no ar e apaga tudo quando a
// entrada padrão fecha (inclusive se o teste morrer).
import { spawn, spawnSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { existsSync, mkdtempSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import pg from 'pg';

const dist = join(import.meta.dirname, '../../../apps/api/dist');
if (!existsSync(join(dist, 'main.js'))) {
  console.error('Compile a api antes: npm run test:sync cuida disso');
  process.exit(1);
}
const servidor = { host: '127.0.0.1', port: 5433, user: 'teste', password: 'teste' };
const sql = async (texto) => {
  const c = new pg.Client({ ...servidor, database: 'postgres' });
  await c.connect();
  await c.query(texto).finally(() => c.end());
};
const portaLivre = () =>
  new Promise((ok) => {
    const s = createServer().listen(0, '127.0.0.1', () => {
      const { port } = s.address();
      s.close(() => ok(port));
    });
  });

const banco = `conceito_sync_${randomBytes(6).toString('hex')}`;
const dados = mkdtempSync(join(tmpdir(), 'conceito-sync-dados-'));
const estado = mkdtempSync(join(tmpdir(), 'conceito-sync-estado-'));
const senha = randomBytes(12).toString('hex');
const porta = await portaLivre();
const url = `http://127.0.0.1:${porta}`;
let api;

async function fechar(codigo) {
  if (api && api.exitCode === null) {
    const fim = new Promise((ok) => api.once('exit', ok));
    api.kill('SIGTERM');
    setTimeout(() => api.kill('SIGKILL'), 3000).unref();
    await fim;
  }
  await sql(`DROP DATABASE IF EXISTS ${banco} WITH (FORCE)`);
  rmSync(dados, { recursive: true, force: true });
  rmSync(estado, { recursive: true, force: true });
  process.exit(codigo);
}

try {
  await sql(`CREATE DATABASE ${banco}`);
  const env = {
    PATH: process.env.PATH,
    NODE_ENV: 'test',
    LOG_LEVEL: 'error',
    PORT: String(porta),
    DB_HOST: servidor.host,
    DB_PORT: String(servidor.port),
    DB_USER: servidor.user,
    DB_PASSWORD: servidor.password,
    DB_NAME: banco,
    DATA_DIR: dados,
    // Vazia: quem testa escreve nela o que o serviço de backup anotaria.
    BACKUP_ESTADO: estado,
    PERFIS: 'backup',
  };
  const cli = (nome, args, input) => {
    const r = spawnSync(process.execPath, [join(dist, 'cli', nome), ...args], {
      env,
      input,
      encoding: 'utf8',
    });
    if (r.status !== 0) throw new Error(`${nome}: ${r.stderr}`);
    return r.stdout;
  };
  env.EMERGENCIA_SENHA_HASH = cli('senha-emergencia.js', [], senha).trim().split(/=(.*)/s)[1];
  api = spawn(process.execPath, [join(dist, 'main.js')], {
    env,
    stdio: ['ignore', process.stderr, 'inherit'],
  });
  for (let i = 0; ; i++) {
    if ((await fetch(`${url}/health`).catch(() => null))?.ok) break;
    if (i > 200 || api.exitCode !== null) throw new Error('a api não subiu');
    await new Promise((ok) => setTimeout(ok, 100));
  }

  const contas = [];
  for (const nome of ['Ana', 'Beto']) {
    const usuario = `${nome.toLowerCase()}@exemplo.com`;
    cli('usuario.js', ['criar', usuario, nome, '--admin']);
    const chamar = async (caminho, corpo, cookie = '') => {
      const r = await fetch(`${url}/api/v1/auth/${caminho}`, {
        method: 'POST',
        headers: { 'content-type': 'application/json', 'X-Conceito-CSRF': '1', cookie },
        body: JSON.stringify(corpo),
      });
      if (!r.ok) throw new Error(`${caminho}: ${r.status} ${await r.text()}`);
      return r;
    };
    const entrada = await chamar('emergencia', { email: usuario, senha });
    const cookie = entrada.headers.getSetCookie()[0].split(';')[0];
    const app = await (await chamar('senhas-app', { nome: 'teste' }, cookie)).json();
    contas.push({ usuario, senha: app.senha, cookie });
  }
  console.log(JSON.stringify({ url, dados, estado, banco, contas }));
} catch (e) {
  console.error(e);
  await fechar(1);
}
process.stdin.resume().on('end', () => void fechar(0));
process.on('SIGINT', () => void fechar(0));
