// scripts/configurar-backup.sh com um docker de mentira: o que ele pergunta, grava e recusa.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  chmodSync,
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterEach, beforeEach, test } from 'node:test';

const raiz = join(import.meta.dirname, '../..');
let dir;
beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), 'configurar-'));
  cpSync(join(raiz, 'scripts'), join(dir, 'scripts'), { recursive: true });
  mkdirSync(join(dir, 'bin'));
  writeFileSync(
    join(dir, 'bin/docker'),
    `#!/bin/bash
echo "$BACKUP_SERVIDOR|$BACKUP_DIR|$*" >> "${dir}/chamadas"
case "$*" in
  *' identidade') echo '256 SHA256:abc' ;;
  *' chave') echo 'ssh-ed25519 AAAA conceito-backup' ;;
  *' iniciar') [ ! -f "${dir}/falhar" ] ;;
esac
`,
  );
  chmodSync(join(dir, 'bin/docker'), 0o755);
  env('tailscale');
});
afterEach(() => rmSync(dir, { recursive: true, force: true }));

const env = (perfis, servidor = '') =>
  writeFileSync(
    join(dir, '.env'),
    `COMPOSE_PROFILES=${perfis}\nDATA_DIR=${dir}\nBACKUP_DIR=/mnt/backup\nBACKUP_SERVIDOR=${servidor}\nBACKUP_HORA=03:00\n`,
  );
const rodar = (...respostas) => {
  const r = spawnSync('bash', ['scripts/configurar-backup.sh'], {
    cwd: dir,
    input: respostas.map((x) => `${x}\n`).join(''),
    encoding: 'utf8',
    env: { ...process.env, PATH: `${dir}/bin:${process.env.PATH}` },
  });
  const texto = readFileSync(join(dir, '.env'), 'utf8');
  return {
    ok: r.status === 0,
    saida: r.stdout + r.stderr,
    env: Object.fromEntries(
      texto
        .trim()
        .split('\n')
        .map((l) => l.split(/=(.*)/s).slice(0, 2)),
    ),
    chamadas: () => readFileSync(join(dir, 'chamadas'), 'utf8'),
  };
};

test('outro servidor: mostra a linha para rodar nele e liga', () => {
  const r = rodar(2, '127.0.0.1', '192.0.2.9', '', 'ana', '', 's', '');
  assert.ok(r.ok, r.saida);
  assert.match(r.saida, /este mesmo computador/);
  assert.match(r.saida, /restrict,command="internal-sftp" ssh-ed25519 AAAA/);
  assert.equal(r.env.BACKUP_SERVIDOR, 'sftp://ana@192.0.2.9:22/conceito-backup');
  assert.equal(r.env.COMPOSE_PROFILES, 'tailscale,backup');
  assert.match(r.chamadas(), /^sftp:.*iniciar$/m);
  assert.match(r.chamadas(), /compose up -d\n$/);
});

test(
  'outro disco: recusa o mesmo disco e o que não está montado',
  { skip: process.platform !== 'linux' },
  () => {
    env('backup', 'sftp://ana@192.0.2.9:22/x');
    const r = rodar(1, dir, '/', '/dev/shm');
    assert.ok(r.ok, r.saida);
    assert.match(r.saida, /Não há disco montado/);
    assert.equal(r.env.BACKUP_DIR, '/dev/shm');
    assert.equal(r.env.BACKUP_SERVIDOR, '');
    assert.equal(r.env.COMPOSE_PROFILES, 'backup');
  },
);

test('se não der certo, o .env fica como estava', () => {
  writeFileSync(join(dir, 'falhar'), '');
  const r = rodar(2, '192.0.2.9', '', 'ana', '', 's', '', 'n');
  assert.ok(!r.ok);
  assert.equal(r.env.COMPOSE_PROFILES, 'tailscale');
  assert.equal(r.env.BACKUP_SERVIDOR, '');
  assert.ok(!rodar(2, '192.0.2.9', '', 'ana', '', 'n').ok, 'identidade recusada');
});

test('desligar pede confirmação e mantém os outros serviços', () => {
  env('tailscale,backup');
  assert.equal(rodar(3, 'n').env.COMPOSE_PROFILES, 'tailscale,backup');
  assert.equal(rodar(3, 's').env.COMPOSE_PROFILES, 'tailscale');
  assert.equal(rodar('').env.COMPOSE_PROFILES, 'tailscale');
});
