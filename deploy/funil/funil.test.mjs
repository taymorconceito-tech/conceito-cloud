// Roda o funil.sh na imagem real do Tailscale, com um `tailscale` e uma API de mentira.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { chmodSync, existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, afterEach, before, beforeEach, test } from 'node:test';
import { setTimeout as esperar } from 'node:timers/promises';

const IMAGEM = 'tailscale/tailscale:stable';
const SCRIPT = join(import.meta.dirname, 'funil.sh');
const LIGAR = 'funnel --bg --yes --https=8443 http://web:8443';
const DESLIGAR = 'funnel --https=8443 off';

// Guarda o estado num arquivo e anota os comandos que mudam algo. A 443 (Serve) está sempre lá.
const TAILSCALE = `#!/bin/sh
case "$*" in
  'funnel status --json')
    [ ! -e /falso/mudo ] || exit 1
    funil=false; [ ! -e /falso/ligado ] || funil=true
    printf '{\\n  "TCP": {"443": {"HTTPS": true}, "8443": {"HTTPS": true}},\\n'
    printf '  "AllowFunnel": {\\n    "n.exemplo.ts.net:8443": %s\\n  }\\n}\\n' $funil ;;
  '${LIGAR}')
    echo "$*" >> /falso/comandos; [ ! -e /falso/recusa ] || exit 1; touch /falso/ligado ;;
  '${DESLIGAR}')
    echo "$*" >> /falso/comandos; rm /falso/ligado ;;
  *) echo "inesperado: $*" >> /falso/comandos; exit 1 ;;
esac
`;

let api, resposta, consultas, dir, nome, processo;

before(async () => {
  api = createServer((req, res) => {
    consultas++;
    const [status, corpo] = req.url === '/internal/links/ativos' ? resposta : [404, ''];
    res.writeHead(status).end(corpo);
  });
  await new Promise((ok) => api.listen(0, '127.0.0.1', ok));
});
after(() => api.close());

beforeEach(() => {
  resposta = [200, '{"ativos":false}'];
  consultas = 0;
  dir = mkdtempSync(join(tmpdir(), 'funil-'));
  chmodSync(dir, 0o777);
  writeFileSync(join(dir, 'tailscale'), TAILSCALE, { mode: 0o755 });
});
afterEach(async () => {
  await parar();
  rmSync(dir, { recursive: true, force: true });
});

function iniciar() {
  nome = `funil-teste-${process.pid}-${Date.now()}`;
  const usuario = `${process.getuid()}:${process.getgid()}`;
  processo = spawn(
    'docker',
    // prettier-ignore
    ['run', '--rm', '--init', '--name', nome, '--network', 'host', '--user', usuario,
      '-v', `${SCRIPT}:/funil.sh:ro`, '-v', `${dir}:/falso`,
      '-e', 'PATH=/falso:/usr/bin:/bin', '-e', 'INTERVALO=0.2',
      '-e', `API_URL=http://127.0.0.1:${api.address().port}`,
      '--entrypoint', 'sh', IMAGEM, '/funil.sh'],
    { stdio: 'ignore' },
  );
}

async function parar() {
  if (!processo) return;
  const fim = processo.exitCode === null && new Promise((ok) => processo.once('exit', ok));
  execFileSync('docker', ['stop', nome], { stdio: 'ignore' });
  await fim;
  processo = undefined;
}

const ligado = () => existsSync(join(dir, 'ligado'));
const marcar = (arquivo) => writeFileSync(join(dir, arquivo), '');
const comandos = () =>
  existsSync(join(dir, 'comandos'))
    ? readFileSync(join(dir, 'comandos'), 'utf8').trim().split('\n')
    : [];

async function ate(condicao) {
  for (let i = 0; i < 300; i++) {
    if (condicao()) return;
    await esperar(50);
  }
  assert.fail(`não aconteceu: ${condicao}`);
}
const maisConsultas = (n) => {
  const alvo = consultas + n;
  return ate(() => consultas >= alvo);
};

test('liga com link ativo e desliga sem nenhum, um comando por mudança', async () => {
  iniciar();
  await maisConsultas(3);
  assert.deepEqual(comandos(), []);
  resposta = [200, '{"ativos":true}'];
  await ate(ligado);
  await maisConsultas(3);
  assert.deepEqual(comandos(), [LIGAR]);
  resposta = [200, '{"ativos":false}'];
  await ate(() => !ligado());
  await maisConsultas(3);
  assert.deepEqual(comandos(), [LIGAR, DESLIGAR]);
});

test('ao subir, desliga um Funnel que ficou ligado de antes', async () => {
  marcar('ligado');
  iniciar();
  await ate(() => !ligado());
});

test('API fora do ar: tolera uma falha, mas desliga se continuar', async () => {
  resposta = [200, '{"ativos":true}'];
  iniciar();
  await ate(ligado);
  resposta = [500, ''];
  await maisConsultas(1);
  resposta = [200, '{"ativos":true}'];
  await maisConsultas(3);
  assert.deepEqual(comandos(), [LIGAR]);
  resposta = [500, ''];
  await ate(() => !ligado());
});

test('resposta estranha nunca liga', async () => {
  resposta = [200, '<html>true</html>'];
  iniciar();
  await maisConsultas(5);
  assert.deepEqual(comandos(), []);
});

test('se o Tailscale recusar ou não responder, tenta de novo', async () => {
  marcar('mudo');
  marcar('recusa');
  resposta = [200, '{"ativos":true}'];
  iniciar();
  await maisConsultas(3);
  assert.deepEqual(comandos(), []);
  rmSync(join(dir, 'mudo'));
  await ate(() => comandos().length >= 2);
  assert.equal(ligado(), false);
  rmSync(join(dir, 'recusa'));
  await ate(ligado);
});

test('ao parar o serviço, desliga', async () => {
  resposta = [200, '{"ativos":true}'];
  iniciar();
  await ate(ligado);
  await parar();
  assert.equal(ligado(), false);
});
