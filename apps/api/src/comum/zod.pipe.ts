import type { PipeTransform } from '@nestjs/common';
import type { z } from 'zod';
import { ErroApp } from './erros.js';

/** Uso: `@Body(validar(esquema)) corpo: z.infer<typeof esquema>` */
export function validar<T extends z.ZodType>(esquema: T): PipeTransform<unknown, z.infer<T>> {
  return {
    transform(valor) {
      const r = esquema.safeParse(valor);
      if (r.success) return r.data;
      throw new ErroApp(
        400,
        'dados_invalidos',
        'Dados inválidos',
        r.error.issues.map((i) => ({ campo: i.path.join('.'), problema: i.message })),
      );
    },
  };
}
