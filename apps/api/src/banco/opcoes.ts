import type { DataSourceOptions } from 'typeorm';
import type { Ambiente } from '../config/ambiente.js';
import { entidades } from './entidades.js';
import { EsquemaInicial1765500000000 } from './migracoes/1765500000000-esquema-inicial.js';
import { Geracao1765600000000 } from './migracoes/1765600000000-geracao.js';

type AmbienteBanco = Pick<Ambiente, 'DB_HOST' | 'DB_PORT' | 'DB_USER' | 'DB_PASSWORD' | 'DB_NAME'>;

export function opcoesDoBanco(env: AmbienteBanco): DataSourceOptions {
  return {
    type: 'postgres',
    host: env.DB_HOST,
    port: env.DB_PORT,
    username: env.DB_USER,
    password: env.DB_PASSWORD,
    database: env.DB_NAME,
    entities: entidades,
    migrations: [EsquemaInicial1765500000000, Geracao1765600000000],
    migrationsRun: true,
    synchronize: false,
  };
}
