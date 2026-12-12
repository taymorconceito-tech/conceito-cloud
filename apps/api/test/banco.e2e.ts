import 'reflect-metadata';
import { afterAll, beforeAll, describe, expect, it } from '@jest/globals';
import { DataSource } from 'typeorm';
import { entidades } from '../src/banco/entidades.js';
import { opcoesDoBanco } from '../src/banco/opcoes.js';
import { criarBancoDeTeste } from './apoio/banco.js';

describe('migrações', () => {
  let banco: Awaited<ReturnType<typeof criarBancoDeTeste>>;
  let ds: DataSource;
  const tabelas = async () =>
    (
      await ds.query(
        `SELECT table_name FROM information_schema.tables
         WHERE table_schema = 'public' AND table_name <> 'migrations'`,
      )
    ).length;

  beforeAll(async () => {
    banco = await criarBancoDeTeste();
    ds = await new DataSource({ ...opcoesDoBanco(banco.env), migrationsRun: false }).initialize();
  });
  afterAll(async () => {
    await ds?.destroy();
    await banco?.apagar();
  });

  it('sobe, desce e sobe de novo num banco limpo', async () => {
    await ds.runMigrations();
    expect(await tabelas()).toBe(entidades.length + 1); // + nuvem, que não é entidade
    for (const _ of ds.migrations) await ds.undoLastMigration();
    expect(await tabelas()).toBe(0);
    await ds.runMigrations();
  });

  it('as colunas de cada entidade existem no banco', async () => {
    for (const e of entidades) await expect(ds.getRepository(e).find()).resolves.toEqual([]);
  });

  it('recusa dois nomes iguais na raiz, mas aceita se um estiver excluído', async () => {
    const [{ id: espaco }] = await ds.query(
      `INSERT INTO spaces (tipo, raiz) VALUES ('empresa', 'empresa') RETURNING id`,
    );
    const inserir = (excluido: Date | null) =>
      ds.query(
        `INSERT INTO nodes (space_id, nome, nome_chave, tipo, etag, excluido_em)
         VALUES ($1, 'A', 'a', 'pasta', 'x', $2)`,
        [espaco, excluido],
      );
    await inserir(null);
    await expect(inserir(null)).rejects.toThrow(/nodes_nome_unico/);
    await inserir(new Date());
  });
});
