// Garantias do docker-compose de produção que um ajuste distraído poderia derrubar.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { test } from 'node:test';

const { services } = JSON.parse(
  execFileSync(
    'docker',
    ['compose', '-f', 'docker-compose.yml', '--profile', '*', 'config', '--format', 'json'],
    {
      cwd: new URL('..', import.meta.url),
      env: { ...process.env, POSTGRES_PASSWORD: 'x' },
      encoding: 'utf8',
    },
  ),
);
const monta = (servico, alvo) => services[servico].volumes.find((v) => v.target === alvo);

test('só a manutenção local abre porta no computador', () => {
  for (const [nome, s] of Object.entries(services))
    for (const p of s.ports ?? []) assert.equal(p.host_ip, '127.0.0.1', nome);
});

test('o backup só lê os dados, e só a restauração escreve', () => {
  assert.equal(monta('backup', '/dados').read_only, true);
  assert.ok(!monta('restaurar', '/dados').read_only);
  assert.equal(monta('restaurar', '/dados').source, monta('api', '/dados').source);
});

test('disco de backup ausente é erro, não uma pasta nova no disco do servidor', () => {
  assert.notEqual(monta('backup', '/backup').bind?.create_host_path, true);
});

test('quem lida com a internet não alcança o banco', () => {
  const noBanco = Object.entries(services).filter(([, s]) => 'banco' in s.networks);
  assert.deepEqual(noBanco.map(([n]) => n).sort(), ['api', 'backup', 'db', 'restaurar']);
  assert.deepEqual(Object.keys(services.db.networks), ['banco']);
});

test('tailscale, funil, backup e restaurar só sobem quando pedidos', () => {
  const comPerfil = Object.entries(services).filter(([, s]) => s.profiles?.length);
  assert.deepEqual(comPerfil.map(([n]) => n).sort(), ['backup', 'funil', 'restaurar', 'tailscale']);
  assert.deepEqual(services.restaurar.profiles, ['restaurar']);
});

test('a api sabe do backup, sem poder mexer nele nem ver a chave', () => {
  assert.equal(monta('api', '/backup-estado').read_only, true);
  assert.equal(monta('api', '/backup-estado').source, monta('backup', '/estado').source);
  assert.equal(monta('api', '/chave'), undefined);
});
