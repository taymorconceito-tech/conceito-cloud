// Roda scripts/acesso-ssh.sh num Ubuntu com SSH de verdade e tenta abusar da chave autorizada.
import assert from 'node:assert/strict';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { chmodSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { setTimeout as esperar } from 'node:timers/promises';

const nome = `ssh-teste-${process.pid}`;
const raiz = join(import.meta.dirname, '../..');
const docker = (...args) => execFileSync('docker', args, { encoding: 'utf8', stdio: 'pipe' });
const script = (...args) =>
  spawnSync('docker', ['exec', nome, 'bash', '/scripts/acesso-ssh.sh', ...args], {
    encoding: 'utf8',
  });
let dir, porta, chave, identidade;

const opcoes = () => [
  '-F',
  '/dev/null',
  '-p',
  porta,
  '-i',
  join(dir, 'chave'),
  '-o',
  `UserKnownHostsFile=${join(dir, 'conhecidos')}`,
  '-o',
  'StrictHostKeyChecking=accept-new',
  '-o',
  'IdentitiesOnly=yes',
  '-o',
  'IdentityAgent=none',
  '-o',
  'BatchMode=yes',
  '-o',
  'ExitOnForwardFailure=yes',
];
const ssh = (args, resto = []) =>
  spawnSync('ssh', [...opcoes(), ...args, 'conceito-nuvem@127.0.0.1', ...resto], {
    encoding: 'utf8',
    timeout: 15_000,
  });
const portaLivre = () =>
  new Promise((ok) => {
    const s = createServer().listen(0, '127.0.0.1', () => {
      const { port } = s.address();
      s.close(() => ok(port));
    });
  });
/** O que se lê, pelo túnel, de um endereço do servidor. Nulo se o túnel ou a conexão forem recusados. */
async function peloTunel(alvo, caminho = '/') {
  const local = await portaLivre();
  const p = spawn(
    'ssh',
    [...opcoes(), '-N', '-L', `127.0.0.1:${local}:${alvo}`, 'conceito-nuvem@127.0.0.1'],
    { stdio: 'ignore' },
  );
  try {
    for (let i = 0; i < 40 && p.exitCode === null; i++) {
      try {
        return await (await fetch(`http://127.0.0.1:${local}${caminho}`)).text();
      } catch (e) {
        if (e.cause?.code !== 'ECONNREFUSED') return null; // ligou, mas o servidor não deixou
        await esperar(100);
      }
    }
    return null;
  } finally {
    p.kill();
  }
}

before(async () => {
  dir = mkdtempSync(join(tmpdir(), 'ssh-'));
  docker(
    'build',
    '-q',
    '-t',
    'conceito-ssh-teste',
    '-f',
    join(import.meta.dirname, 'Dockerfile.teste'),
    import.meta.dirname,
  );
  // prettier-ignore
  docker('run', '-d', '--rm', '--init', '--name', nome, '-p', '127.0.0.1::22',
    '-v', `${raiz}/scripts:/scripts:ro`, 'conceito-ssh-teste');
  porta = docker('port', nome, '22').trim().split(':').pop();
  execFileSync('ssh-keygen', ['-q', '-t', 'ed25519', '-N', '', '-C', '', '-f', join(dir, 'chave')]);
  // No Codespace, a pasta temporária abre a permissão de tudo o que nasce nela.
  chmodSync(join(dir, 'chave'), 0o600);
  chave = readFileSync(join(dir, 'chave.pub'), 'utf8').trim();
  identidade = docker('exec', nome, 'ssh-keygen', '-lf', '/etc/ssh/ssh_host_ed25519_key.pub').split(
    ' ',
  )[1];
  for (let i = 0; i < 50 && !/Permission denied/.test(ssh([]).stderr); i++) await esperar(100);
});
after(() => {
  try {
    docker('rm', '-f', nome);
  } catch {
    // não chegou a subir
  }
  rmSync(dir, { recursive: true, force: true });
});

test('antes de autorizar, a chave não entra', async () => {
  assert.match(ssh(['-N']).stderr, /Permission denied/);
  assert.match(script('listar').stdout, /Nenhum/);
});

test('recusa nome, chave ou identidade que não prestam, sem mudar nada', () => {
  for (const args of [
    ['autorizar', 'PC da Ana', chave],
    ['autorizar', '-x', chave],
    ['autorizar', 'PC', `command="sh" ${chave}`],
    ['autorizar', 'PC', `${chave}\nssh-ed25519 ${'A'.repeat(68)}`],
    ['autorizar', 'PC', `ssh-ed25519 ${'A'.repeat(68)}`],
    ['autorizar', 'PC', chave, 'SHA256:outro'],
    ['autorizar', 'PC'],
    ['revogar', 'PC'],
    ['apagar', 'PC'],
  ])
    assert.notEqual(script(...args).status, 0, args.join(' '));
  assert.match(script('listar').stdout, /Nenhum/);
  assert.throws(() => docker('exec', nome, 'id', 'conceito-nuvem'));
});

test('a chave autorizada chega à nuvem, e só a ela', async () => {
  const r = script('autorizar', 'PC-Ana', chave, identidade);
  assert.equal(r.status, 0, r.stderr);
  // O sshd acabou de recarregar as regras, e fica um instante sem atender.
  let resposta = null;
  for (let i = 0; i < 20 && resposta === null; i++) {
    resposta = await peloTunel('127.0.0.1:18080', '/health/');
    await esperar(100);
  }
  assert.equal(resposta, 'NUVEM\n');

  const dentro = "import urllib.request as u; print(u.urlopen('http://127.0.0.1:5432/').read())";
  assert.match(docker('exec', nome, 'python3', '-c', dentro), /SEGREDO/);
  assert.equal(await peloTunel('127.0.0.1:5432'), null, 'outra porta do servidor');
  assert.equal(await peloTunel('localhost:5432'), null);
  assert.equal(await peloTunel('[::1]:5432'), null);
  for (const [args, resto] of [
    [[], ['id']],
    [['-tt'], []],
    [['-s'], ['sftp']],
    [['-N', '-R', '127.0.0.1:9999:127.0.0.1:22'], []],
    [['-N', '-R', `/tmp/x:127.0.0.1:22`], []],
  ]) {
    const t = ssh(args, resto);
    assert.notEqual(t.status, 0, args.join(' '));
    assert.notEqual(t.status, null, `ficou aberto: ${args.join(' ')}`);
    assert.doesNotMatch(t.stdout, /uid=/);
  }
});

test('autorizar de novo troca a chave do mesmo computador e não mexe nos outros', () => {
  assert.equal(script('autorizar', 'PC-Beto', chave).status, 0);
  assert.equal(script('autorizar', 'PC-Ana', chave, identidade).status, 0);
  assert.deepEqual(script('listar').stdout.trim().split('\n').sort(), ['PC-Ana', 'PC-Beto']);
  assert.equal(script('revogar', 'PC-Beto').status, 0);
  assert.equal(script('listar').stdout.trim(), 'PC-Ana');
});

test('o SSH de quem administra continua igual', () => {
  const regras = docker('exec', nome, 'sshd', '-T', '-C', 'user=admin,host=x,addr=192.0.2.1');
  assert.match(regras, /^permitopen any$/m);
  assert.match(regras, /^authorizedkeysfile \.ssh\/authorized_keys/m);
  assert.match(regras, /^maxsessions 10$/m);
});

test('fechar a senha vale só para a internet, e não tranca quem entrou por ela sem chave', () => {
  const aceitaSenha = (addr) =>
    /^passwordauthentication yes$/m.test(
      docker('exec', nome, 'sshd', '-T', '-C', `user=admin,host=x,addr=${addr}`),
    );
  const fechar = (...env) => docker('exec', ...env, nome, 'bash', '/scripts/fechar-senha-ssh.sh');
  assert.ok(aceitaSenha('203.0.113.9'));
  assert.match(fechar('-e', 'SSH_CONNECTION=203.0.113.9 5 192.168.0.2 22'), /ATENÇÃO/);
  assert.ok(aceitaSenha('203.0.113.9'));

  assert.match(fechar(), /só aceita senha de dentro da rede/);
  for (const addr of ['203.0.113.9', '172.32.0.1', '2001:db8::9'])
    assert.ok(!aceitaSenha(addr), addr);
  for (const addr of ['192.168.1.7', '10.1.1.1', '172.20.0.3', '::1'])
    assert.ok(aceitaSenha(addr), addr);
  assert.match(fechar(), /já não aceita senha/);
});

test('pela internet, só o usuário do túnel entra, e as outras regras dele continuam', () => {
  const efetivo = (user, addr) =>
    docker('exec', nome, 'sshd', '-T', '-C', `user=${user},host=x,addr=${addr}`);
  const regra = (...args) =>
    docker('exec', nome, 'bash', '/scripts/so-app-na-internet.sh', ...args);
  assert.match(regra(), /só aceita o app/);
  for (const addr of ['203.0.113.9', '2001:db8::9'])
    assert.deepEqual(efetivo('root', addr).match(/^allowusers .*$/gm), [
      'allowusers conceito-nuvem',
    ]);
  for (const addr of ['192.168.1.7', '10.1.1.1', '::1', 'fe80::1'])
    assert.doesNotMatch(efetivo('root', addr), /^allowusers/m);
  assert.match(efetivo('conceito-nuvem', '203.0.113.9'), /^permitopen 127\.0\.0\.1:18080$/m);
  assert.match(efetivo('conceito-nuvem', '203.0.113.9'), /^passwordauthentication no$/m);
  regra('desligar');
  assert.doesNotMatch(efetivo('root', '203.0.113.9'), /^allowusers/m);
  regra();
});

test('revogar derruba na hora quem estava ligado', async () => {
  const p = spawn('ssh', [...opcoes(), '-N', 'conceito-nuvem@127.0.0.1'], { stdio: 'ignore' });
  const saiu = new Promise((ok) => p.once('exit', () => ok('caiu')));
  await esperar(1500);
  assert.equal(p.exitCode, null);
  assert.equal(script('revogar', 'PC-Ana').status, 0);
  assert.equal(await Promise.race([saiu, esperar(5000, 'ficou')]), 'caiu');
  assert.match(ssh(['-N']).stderr, /Permission denied/);
});
