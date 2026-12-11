import { Global, Module } from '@nestjs/common';
import { validarAmbiente } from './ambiente.js';

/** Injete com `@Inject(AMBIENTE) env: Ambiente`. */
export const AMBIENTE = Symbol('AMBIENTE');

@Global()
@Module({
  providers: [{ provide: AMBIENTE, useFactory: () => validarAmbiente(process.env) }],
  exports: [AMBIENTE],
})
export class ConfiguracaoModule {}
