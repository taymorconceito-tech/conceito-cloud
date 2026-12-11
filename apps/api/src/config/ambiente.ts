import { z } from 'zod';

const esquema = z.object({
  NODE_ENV: z.enum(['development', 'test', 'production']).default('development'),
  PORT: z.coerce.number().int().min(0).max(65535).default(3000),
  LOG_LEVEL: z.enum(['silent', 'fatal', 'error', 'warn', 'info', 'debug', 'trace']).default('info'),
  DB_HOST: z.string().min(1),
  DB_PORT: z.coerce.number().int().positive().default(5432),
  DB_USER: z.string().min(1),
  DB_PASSWORD: z.string().min(1),
  DB_NAME: z.string().min(1),
  DATA_DIR: z.string().startsWith('/', 'deve ser um caminho absoluto'),
});

export type Ambiente = z.infer<typeof esquema>;

/** Valida as variáveis na subida. O erro lista todas as que faltam, sem mostrar valores. */
export function validarAmbiente(bruto: Record<string, unknown>): Ambiente {
  // No compose, uma variável não preenchida chega como texto vazio: conta como ausente.
  const preenchidas = Object.fromEntries(
    Object.entries(bruto).filter(([, v]) => v !== '' && v !== undefined),
  );
  const resultado = esquema.safeParse(preenchidas);
  if (resultado.success) return resultado.data;
  const problemas = resultado.error.issues.map((i) => {
    const nome = i.path.join('.');
    return nome in preenchidas ? `${nome}: ${i.message}` : `${nome}: obrigatória e não definida`;
  });
  throw new Error(`Configuração inválida. Corrija o .env:\n  - ${problemas.join('\n  - ')}`);
}
