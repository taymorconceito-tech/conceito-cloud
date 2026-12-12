import type { MigrationInterface, QueryRunner } from 'typeorm';

/**
 * A geração identifica esta nuvem desde a última restauração de backup, que a troca
 * (deploy/backup/backup.sh). Só o número da última mudança não basta para um computador notar que
 * a nuvem voltou no tempo: mudanças novas podem tê-lo alcançado.
 */
export class Geracao1765600000000 implements MigrationInterface {
  async up(q: QueryRunner): Promise<void> {
    await q.query(`
      CREATE TABLE nuvem (
        unica boolean PRIMARY KEY DEFAULT true CHECK (unica),
        geracao uuid NOT NULL DEFAULT gen_random_uuid()
      );
      INSERT INTO nuvem DEFAULT VALUES;
    `);
  }

  async down(q: QueryRunner): Promise<void> {
    await q.query('DROP TABLE nuvem');
  }
}
