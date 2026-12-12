// Sobe o nginx real com a configuração de produção, na frente de uma api de mentira que devolve
// o que recebeu. Assim dá para ver exatamente o que passa por cada porta.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { request } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { setTimeout as esperar } from 'node:timers/promises';

const nome = `nginx-teste-${process.pid}`;
const TOKEN = 'abcdefghijklmnopqrstuv';
const docker = (...args) => execFileSync('docker', args, { encoding: 'utf8', stdio: 'pipe' });

const API = `require('node:http').createServer((req, res) => {
  if (req.url === '/api/recusa') return res.writeHead(401, { connection: 'close' }).end('não');
  let bytes = 0;
  req.on('data', (d) => (bytes += d.length)).on('end', () =>
    res.writeHead(200, { 'content-type': 'application/json', etag: '"x"' })
      .end(JSON.stringify({ metodo: req.method, url: req.url, cab: req.headers, bytes })));
}).listen(3000)`;

let dir, portas;

before(async () => {
  dir = mkdtempSync(join(tmpdir(), 'nginx-'));
  chmodSync(dir, 0o755);
  mkdirSync(join(dir, 'assets'));
  chmodSync(join(dir, 'assets'), 0o755);
  writeFileSync(join(dir, 'index.html'), 'INTERFACE');
  writeFileSync(join(dir, 'assets/leitor-abc.mjs'), 'export {}');
  writeFileSync(join(dir, 'manifest.webmanifest'), '{}');
  docker('network', 'create', nome);
  // prettier-ignore
  docker('run', '-d', '--rm', '--init', '--name', `${nome}-api`, '--network', nome,
    '--network-alias', 'api', 'node:26-alpine', 'node', '-e', API);
  // prettier-ignore
  docker('run', '-d', '--rm', '--name', nome, '--network', nome,
    '-p', '127.0.0.1::80', '-p', '127.0.0.1::8443',
    '-e', 'NGINX_ENVSUBST_FILTER=^FIREBASE_', '-e', 'FIREBASE_AUTH_DOMAIN=x.firebaseapp.com',
    '-v', `${import.meta.dirname}:/etc/nginx/templates:ro`,
    '-v', `${dir}:/usr/share/nginx/html:ro`, 'nginx:stable-alpine');
  const porta = (p) => Number(docker('port', nome, p).trim().split(':').pop());
  portas = { privada: porta('80'), publica: porta('8443') };
  for (let i = 0; i < 100; i++) {
    if ((await pedir('privada', '/health').catch(() => null))?.status === 200) return;
    await esperar(100);
  }
  assert.fail(
    `o nginx não subiu:\n${execFileSync('docker', ['logs', nome], { encoding: 'utf8' })}`,
  );
});
after(() => {
  for (const c of [nome, `${nome}-api`]) {
    try {
      docker('rm', '-f', c);
    } catch {
      // não chegou a subir
    }
  }
  docker('network', 'rm', nome);
  rmSync(dir, { recursive: true, force: true });
});

/** `node:http` e não `fetch`: o caminho precisa ir como foi escrito, sem normalizar. */
function pedir(porta, caminho, { metodo = 'GET', cab = {}, corpo } = {}) {
  return new Promise((ok, erro) => {
    const r = request(
      { host: '127.0.0.1', port: portas[porta], path: caminho, method: metodo, headers: cab },
      (res) => {
        let texto = '';
        res.setEncoding('utf8');
        res.on('data', (d) => (texto += d));
        res.on('end', () =>
          ok({
            status: res.statusCode,
            cab: res.headers,
            texto,
            json: () => JSON.parse(texto),
          }),
        );
      },
    );
    r.on('error', erro);
    r.end(corpo);
  });
}

test(':8443 responde 404 a tudo que não é um link', async () => {
  const caminhos = [
    '/',
    '/index.html',
    '/assets/leitor-abc.mjs',
    '/api',
    '/api/v1/auth/eu',
    '/dav/',
    '/health',
    '/internal/links/ativos',
    '/s',
    '/s/',
    `/s/${TOKEN}/outra`,
    `/s/${TOKEN}/../../api/v1/links`,
    `/s/${TOKEN}/..%2f..%2fapi/v1/links`,
    `/s/%2e%2e/api/v1/links`,
    `//api/v1/links`,
  ];
  for (const c of caminhos) assert.equal((await pedir('publica', c)).status, 404, c);
});

test(':8443 entrega o link, e só o caminho conferido chega à api', async () => {
  for (const fim of ['', '/baixar']) {
    const r = await pedir('publica', `/s/${TOKEN}${fim}?a=1`, {
      cab: { Cookie: 'a=1', Range: 'bytes=3-', Authorization: 'Basic eDp5' },
    });
    const { url, cab } = r.json();
    assert.equal(url, `/s/${TOKEN}${fim}`);
    assert.deepEqual([cab.cookie, cab.range, cab.authorization], ['a=1', 'bytes=3-', undefined]);
  }
  const torto = await pedir('publica', `/api/../s/${TOKEN}`);
  assert.equal(torto.json().url, `/s/${TOKEN}`);
  const senha = await pedir('publica', `/s/${TOKEN}/senha`, { metodo: 'POST', corpo: 'senha=x' });
  assert.deepEqual([senha.json().metodo, senha.json().bytes], ['POST', 7]);
});

test(':8443 recusa outros métodos e corpos grandes', async () => {
  for (const metodo of ['PUT', 'DELETE', 'PROPFIND', 'OPTIONS']) {
    assert.equal((await pedir('publica', `/s/${TOKEN}`, { metodo })).status, 403, metodo);
  }
  const r = await pedir('publica', `/s/${TOKEN}/senha`, {
    metodo: 'POST',
    cab: { 'Content-Length': 5000 },
    corpo: 'x'.repeat(5000),
  });
  assert.equal(r.status, 413);
});

test(':80 leva api, WebDAV e links à api sem mexer no caminho', async () => {
  for (const c of ['/api/v1/itens?q=a%20b', '/dav', '/dav/Meu%2Fx/%C3%A7.txt', `/s/${TOKEN}`]) {
    assert.equal((await pedir('privada', c)).json().url, c);
  }
  const r = await pedir('privada', '/dav/a.txt', {
    metodo: 'MOVE',
    cab: {
      Host: 'nuvem.ts.net',
      Destination: 'https://nuvem.ts.net/dav/b.txt',
      Authorization: 'Basic eDp5',
      'X-Forwarded-For': '100.64.0.7',
    },
  });
  const { metodo, cab } = r.json();
  assert.equal(metodo, 'MOVE');
  assert.equal(cab.host, 'nuvem.ts.net');
  assert.equal(cab.destination, 'https://nuvem.ts.net/dav/b.txt');
  assert.equal(cab.authorization, 'Basic eDp5');
  assert.match(cab['x-forwarded-for'], /^100\.64\.0\.7, /);
});

test(':80 nunca leva /internal à api', async () => {
  for (const c of ['/internal/links/ativos', '//internal/links/ativos', '/api/../internal/links']) {
    assert.equal((await pedir('privada', c)).status, 404, c);
  }
});

test(':80 aceita corpo grande, e a recusa da api no meio do envio chega ao cliente', async () => {
  const corpo = Buffer.alloc(20 * 1024 * 1024);
  const r = await pedir('privada', '/dav/grande.bin', { metodo: 'PUT', corpo });
  assert.equal(r.json().bytes, corpo.length);
  assert.equal((await pedir('privada', '/api/recusa')).status, 401);
});

test('interface: cabeçalhos de segurança, cache e tipos', async () => {
  for (const c of ['/', '/lixeira', '/index.html']) {
    const r = await pedir('privada', c);
    assert.deepEqual([r.status, r.texto], [200, 'INTERFACE'], c);
    assert.match(r.cab['content-security-policy'], /default-src 'none'.*frame-ancestors 'none'/);
    assert.match(r.cab['content-security-policy'], /frame-src https:\/\/x\.firebaseapp\.com;/);
    assert.equal(r.cab['x-content-type-options'], 'nosniff');
    assert.equal(r.cab['cache-control'], 'no-cache');
    assert.equal(r.cab.server, 'nginx');
  }
  const mjs = await pedir('privada', '/assets/leitor-abc.mjs');
  assert.match(mjs.cab['content-type'], /^text\/javascript/);
  assert.match(mjs.cab['cache-control'], /immutable/);
  assert.equal((await pedir('privada', '/assets/antigo.js')).status, 404);
  const manifesto = await pedir('privada', '/manifest.webmanifest');
  assert.match(manifesto.cab['content-type'], /^application\/manifest\+json/);
});

test('conexões presas na porta pública não derrubam a privada', async () => {
  const presas = [];
  const status = [];
  for (let i = 0; i < 90; i++) {
    const r = request(
      {
        host: '127.0.0.1',
        port: portas.publica,
        path: `/s/${TOKEN}/senha`,
        method: 'POST',
        headers: { 'Content-Length': 100 },
        agent: false,
      },
      (res) => {
        status.push(res.statusCode);
        res.resume();
      },
    );
    r.on('error', () => {});
    r.write('x'); // e nunca termina
    presas.push(r);
  }
  await esperar(1000);
  assert.ok(status.filter((s) => s === 429).length >= 25, `recusadas: ${status}`);
  assert.equal((await pedir('privada', '/health')).status, 200);
  for (const r of presas) r.destroy();
  await esperar(3000); // a cota de pedidos por segundo volta
  assert.equal((await pedir('publica', `/s/${TOKEN}`)).status, 200);
});

test('o Windows é levado da raiz para /dav/', async () => {
  const r = await pedir('privada', '/', { metodo: 'OPTIONS', cab: { 'User-Agent': 'DavClnt' } });
  assert.deepEqual([r.status, r.cab.location], [302, '/dav/']);
});

test('o token dos links não aparece no log, nem com a api fora do ar', async () => {
  docker('rm', '-f', `${nome}-api`);
  for (const porta of ['privada', 'publica']) {
    assert.ok((await pedir(porta, `/s/${TOKEN}`)).status >= 500);
  }
  const log = execFileSync('sh', ['-c', `docker logs ${nome} 2>&1`], { encoding: 'utf8' });
  assert.ok(!log.includes(TOKEN), log);
});
