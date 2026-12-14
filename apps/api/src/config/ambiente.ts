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
  /** Vazio: o login com Google fica desligado (503) e só o acesso de emergência funciona. */
  FIREBASE_PROJECT_ID: z.string().min(1).optional(),
  SESSAO_DIAS: z.coerce.number().int().min(1).max(90).default(7),
  /** Hash argon2id em base64 (o "$" do hash seria interpretado pelo compose). Vazio: desligado. */
  EMERGENCIA_SENHA_HASH: z.string().min(1).optional(),
  /** Endereço público dos links, sem barra no fim. Vazio: a interface usa o endereço atual. */
  LINKS_URL: z
    .url()
    .transform((u) => u.replace(/\/+$/, ''))
    .optional(),
  LINK_MAX_DIAS: z.coerce.number().int().min(1).max(30).default(7),
  VERSOES_MAX: z.coerce.number().int().min(1).default(10),
  VERSOES_DIAS: z.coerce.number().int().min(1).default(30),
  LIXEIRA_DIAS: z.coerce.number().int().min(1).default(30),
  /** Onde o serviço de backup anota o que fez. Vazio: não há backup. */
  BACKUP_ESTADO: z.string().startsWith('/').optional(),
  /** Os serviços opcionais ligados (COMPOSE_PROFILES), como "tailscale,backup". */
  PERFIS: z.string().default(''),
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
