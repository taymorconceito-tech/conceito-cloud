// Faz, confere e restaura um backup de verdade: restic e PostgreSQL reais, com o esquema da api.
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { setTimeout as esperar } from 'node:timers/promises';
import { mkdtempSync } from 'node:fs';

const nome = `backup-teste-${process.pid}`;
const IMAGEM = 'conceito-backup-teste';
const docker = (...args) => execFileSync('docker', args, { encoding: 'utf8', stdio: 'pipe' });
const sha = (s) => createHash('sha256').update(s).digest('hex');
let dir;

// Os arquivos são do usuário da api (1000), e quem mexe neles aqui é um contêiner como root.
const shell = (script) =>
  docker('run', '--rm', '-v', `${dir}:/t`, '--entrypoint', 'sh', IMAGEM, '-ec', script);
const sql = (texto, banco = 'conceito') =>
  docker('exec', nome, 'psql', '-U', 'conceito', '-d', banco, '-Atc', texto).trim();

function backup(comando, { dados = 'dados', banco = 'conceito', disco = 'disco', env = [] } = {}) {
  // prettier-ignore
  const r = spawnSync('docker', ['run', '--rm', '--network', nome,
    '--cap-drop', 'ALL', ...['CHOWN', 'DAC_OVERRIDE', 'FOWNER', 'SETUID', 'SETGID', 'KILL'].flatMap((c) => ['--cap-add', c]),
    '-v', `${dir}/${dados}:/dados`, '-v', `${dir}/${disco}:/backup`, '-v', `${dir}/estado:/estado`, '-v', `${dir}/chave:/chave`,
    '-v', `${dir}/env:/config/.env:ro`, '-e', 'RESTIC_PASSWORD=segredo', '-e', 'PGHOST=db', '-e', 'PGUSER=conceito',
    '-e', 'PGPASSWORD=x', '-e', `PGDATABASE=${banco}`, ...env.flatMap((e) => ['-e', e]), IMAGEM, comando],
    { encoding: 'utf8' });
  return { ok: r.status === 0, saida: r.stdout + r.stderr };
}
const certo = (r) => assert.ok(r.ok, r.saida);
const falha = (r, trecho) => {
  assert.ok(!r.ok, `devia falhar: ${r.saida}`);
  assert.match(r.saida, trecho);
};

const ESQUEMA = `
  CREATE TABLE spaces (id uuid PRIMARY KEY, raiz text);
  CREATE TABLE nodes (id uuid PRIMARY KEY, space_id uuid, parent_id uuid, nome text, tipo text,
    sha256 text, tamanho bigint, excluido_em timestamptz);
  CREATE TABLE nuvem (geracao uuid DEFAULT gen_random_uuid());
  INSERT INTO nuvem DEFAULT VALUES;
  CREATE TABLE versions (node_id uuid, n int, sha256 text, tamanho bigint, caminho text);`;

before(async () => {
  docker('build', '-q', '-t', IMAGEM, import.meta.dirname);
  dir = mkdtempSync(join(tmpdir(), 'backup-'));
  docker('network', 'create', nome);
  // prettier-ignore
  docker('run', '-d', '--rm', '--name', nome, '--network', nome, '--network-alias', 'db',
    '-e', 'POSTGRES_USER=conceito', '-e', 'POSTGRES_PASSWORD=x', 'postgres:18-alpine');
  for (let i = 0; ; i++) {
    // Pela rede: durante a preparação ele só atende por dentro.
    const r = spawnSync('docker', ['exec', nome, 'pg_isready', '-h', '127.0.0.1']);
    if (r.status === 0) break;
    assert.ok(i < 100, 'o banco não subiu');
    await esperar(200);
  }
  sql(ESQUEMA);
  const [espaco, pasta] = [randomUUID(), randomUUID()];
  const linhas = [`INSERT INTO spaces VALUES ('${espaco}', 'empresa')`];
  linhas.push(`INSERT INTO nodes VALUES ('${pasta}', '${espaco}', NULL, 'Ação & cia', 'pasta')`);
  const no = (n, pai, texto, extra = 'NULL') => {
    const id = randomUUID();
    linhas.push(
      `INSERT INTO nodes VALUES ('${id}', '${espaco}', ${pai ? `'${pai}'` : 'NULL'}, '${n}', 'arquivo', '${sha(texto)}', ${Buffer.byteLength(texto)}, ${extra})`,
    );
    return id;
  };
  for (let i = 0; i < 20; i++) no(`arquivo ${i} ã.txt`, pasta, `conteúdo ${i}`);
  no('vazio', null, '');
  no('na lixeira', null, 'x', 'now()'); // não precisa estar em arquivos/
  const v = no('com versão', null, 'dois');
  linhas.push(`INSERT INTO versions VALUES ('${v}', 1, '${sha('um')}', 2, '.versoes/${v}/1')`);
  sql(linhas.join(';'));
  shell(`cd /t; mkdir -p dados/.tmp "dados/arquivos/empresa/Ação & cia" dados/.versoes/${v} disco outro estado novo vazia chave
    touch dados/.conceito-cloud dados/arquivos/empresa/vazio dados/.tmp/pedaco; echo SEGREDO=1 > env
    for i in $(seq 0 19); do printf 'conteúdo %s' $i > "dados/arquivos/empresa/Ação & cia/arquivo $i ã.txt"; done
    printf dois > "dados/arquivos/empresa/com versão"; printf um > dados/.versoes/${v}/1
    chown -R 1000:1000 dados`);
});

after(() => {
  spawnSync('docker', ['rm', '-f', nome, `${nome}-ssh`]);
  spawnSync('docker', ['network', 'rm', nome]);
  if (dir) shell('rm -rf /t/* /t/.[!.]*');
});

test('sem o disco de backup, ou sem o de dados, não faz nada e avisa', () => {
  falha(backup('agora'), /O disco de backup está conectado/);
  falha(backup('estado'), /backup: nunca/);
  certo(backup('iniciar'));
  certo(backup('iniciar'));
  falha(backup('agora', { dados: 'vazia' }), /disco desmontado/);
  falha(backup('testar'), /não há backup completo/);
});

test('faz o backup, confere e prova que restaura', () => {
  certo(backup('agora'));
  certo(backup('conferir'));
  const r = backup('testar');
  certo(r);
  assert.match(r.saida, /23 de 23 arquivos conferem/);
  certo(backup('estado'));
  assert.ok(Number(shell('cat /t/estado/inicio')) <= Number(shell('cat /t/estado/backup')));
  assert.equal(backup('mostrar-env').saida, 'SEGREDO=1\n');
  falha(backup('agora', { env: ['RESTIC_PASSWORD=errada'] }), /falhou/);
});

test('restaura do zero, com donos e datas, e só no que está vazio', () => {
  falha(backup('restaurar'), /não está vazia/);
  falha(backup('restaurar', { dados: 'novo' }), /banco não está vazio/);
  sql('CREATE DATABASE outro');
  certo(backup('restaurar', { dados: 'novo', banco: 'outro' }));
  const retrato = (d) =>
    shell(`cd /t/${d}; find . -path ./.tmp -prune -o -print0 | xargs -0 stat -c '%n %u:%g %a %Y' | grep -v '^\\. ' | sort;
      find . -path ./.tmp -prune -o -type f -exec sha256sum {} + | sort -k2`);
  assert.match(retrato('dados'), /arquivo 7 ã\.txt 1000:1000 \d{3} \d{10}/);
  assert.equal(retrato('novo'), retrato('dados'));
  const tudo = 'SELECT md5(string_agg(n::text, chr(10) ORDER BY id)) FROM nodes n';
  assert.equal(sql(tudo, 'outro'), sql(tudo));
  // Os computadores precisam notar que a nuvem voltou no tempo.
  const geracao = 'SELECT geracao FROM nuvem';
  assert.match(sql(geracao, 'outro'), /^[0-9a-f-]{36}$/);
  assert.notEqual(sql(geracao, 'outro'), sql(geracao));
});

test('em outro servidor, só com a chave aceita e a identidade conferida', async () => {
  docker(
    'build',
    '-q',
    '-t',
    'conceito-ssh-teste',
    '-f',
    join(import.meta.dirname, '../ssh/Dockerfile.teste'),
    join(import.meta.dirname, '../ssh'),
  );
  const ssh = `${nome}-ssh`;
  const ligarSsh = async () => {
    // prettier-ignore
    docker('run', '-d', '--rm', '--name', ssh, '--network', nome, '--network-alias', 'copias', 'conceito-ssh-teste');
    for (let i = 0; spawnSync('docker', ['exec', ssh, 'pgrep', '-x', 'sshd']).status !== 0; i++) {
      assert.ok(i < 50, 'o SSH não subiu');
      await esperar(100);
    }
  };
  const aceitar = (linha) =>
    docker(
      'exec',
      '-u',
      'admin',
      ssh,
      'sh',
      '-ec',
      `mkdir -p -m 700 ~/.ssh; echo '${linha}' > ~/.ssh/authorized_keys`,
    );
  const la = { env: ['RESTIC_REPOSITORY=sftp://admin@copias:22/conceito-backup'] };
  await ligarSsh();

  falha(backup('iniciar', la), /não consegui falar/); // identidade desconhecida
  assert.match(backup('identidade', la).saida, /SHA256:/);
  certo(backup('confiar', la));
  const chave = backup('chave', la).saida.trim();
  assert.equal(backup('chave', la).saida.trim(), chave);
  falha(backup('iniciar', la), /não consegui falar/); // chave ainda não aceita
  aceitar(`restrict,command="internal-sftp" ${chave}`);
  falha(backup('agora', la), /não há repositório/);
  falha(backup('estado', la), /backup: nunca/); // o que se sabia era do disco

  certo(backup('iniciar', la));
  certo(backup('iniciar', la));
  falha(backup('iniciar', { env: [...la.env, 'RESTIC_PASSWORD=outra'] }), /outra senha/);
  certo(backup('agora', la));
  certo(backup('conferir', la));
  assert.match(backup('testar', la).saida, /23 de 23 arquivos conferem/);
  certo(backup('estado', la));

  // Outra máquina respondendo no mesmo endereço não recebe nada.
  docker('rm', '-f', ssh);
  await ligarSsh();
  docker('exec', ssh, 'sh', '-c', 'rm /etc/ssh/ssh_host_*; ssh-keygen -A; pkill -HUP -o -x sshd');
  await esperar(500);
  aceitar(chave);
  falha(backup('agora', la), /não consegui falar/);
});

test('o teste de restauração acusa arquivos que não batem com o banco', () => {
  shell(
    `for i in $(seq 0 9); do echo estragado > "/t/dados/arquivos/empresa/Ação & cia/arquivo $i ã.txt"; done`,
  );
  certo(backup('agora'));
  falha(backup('testar'), /10 de 23 arquivos não conferem/);
});

test('o teste de restauração não passa se não souber que arquivos esperar', () => {
  sql('ALTER TABLE versions RENAME TO outra');
  certo(backup('agora'));
  sql('ALTER TABLE outra RENAME TO versions');
  falha(backup('testar'), /não consegui ler a lista/);
});

test('a conferência acusa um disco com defeito', () => {
  shell(
    'for f in $(find /t/disco/conceito/data -type f); do printf X | dd of=$f bs=1 seek=9 conv=notrunc 2>/dev/null; done',
  );
  falha(backup('conferir', {}), /defeito/);
  falha(backup('testar'), /ERRO/);
});

test('a agenda faz na hora o que estava atrasado e para quando pedem', async () => {
  shell('rm -rf /t/estado/*; mkdir -p /t/outro');
  certo(backup('iniciar', { disco: 'outro' }));
  // prettier-ignore
  docker('run', '-d', '--rm', '--name', `${nome}-agenda`, '--network', nome, '-v', `${dir}/dados:/dados:ro`, '-v', `${dir}/outro:/backup`,
    '-v', `${dir}/estado:/estado`, '-v', `${dir}/env:/config/.env:ro`, '-e', 'RESTIC_PASSWORD=segredo', '-e', 'PGHOST=db',
    '-e', 'PGUSER=conceito', '-e', 'PGPASSWORD=x', '-e', 'PGDATABASE=conceito', IMAGEM);
  try {
    for (let i = 0; !/\nfalhou\n/.test(`\n${shell('ls /t/estado')}`); i++) {
      assert.ok(i < 60, docker('logs', `${nome}-agenda`));
      await esperar(500);
    }
    // O backup e a conferência deram certo; o teste acusou os arquivos estragados acima.
    assert.match(shell('cat /t/estado/falhou'), /^\S+ \S+ teste\n$/);
    const antes = Date.now();
    docker('stop', `${nome}-agenda`);
    assert.ok(Date.now() - antes < 5000, 'demorou a parar');
  } finally {
    spawnSync('docker', ['rm', '-f', `${nome}-agenda`]);
  }
});
