import { randomBytes } from 'node:crypto';
import pg from 'pg';

const admin = {
  host: process.env.TEST_DB_HOST ?? '127.0.0.1',
  port: Number(process.env.TEST_DB_PORT ?? 5433),
  user: 'teste',
  password: 'teste',
};

/** Cria um banco vazio e exclusivo, para os arquivos de teste rodarem em paralelo. */
export async function criarBancoDeTeste() {
  const nome = `conceito_test_${randomBytes(6).toString('hex')}`;
  const executar = async (sql: string) => {
    const c = new pg.Client({ ...admin, database: 'postgres' });
    await c.connect();
    try {
      await c.query(sql);
    } finally {
      await c.end();
    }
  };
  await executar(`CREATE DATABASE ${nome}`);
  return {
    env: {
      DB_HOST: admin.host,
      DB_PORT: admin.port,
      DB_USER: admin.user,
      DB_PASSWORD: admin.password,
      DB_NAME: nome,
    },
    apagar: () => executar(`DROP DATABASE ${nome} WITH (FORCE)`),
  };
}
