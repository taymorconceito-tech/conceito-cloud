import { Injectable } from '@nestjs/common';
import { DataSource, In } from 'typeorm';
import { TentativaLogin } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';

const MAX_FALHAS = 5;

/** 5 falhas seguidas bloqueiam a chave por 15 minutos (plano, seção 5). */
@Injectable()
export class LimiteService {
  constructor(private readonly banco: DataSource) {}

  /**
   * Conta a tentativa ANTES de conferir a senha, numa operação atômica: assim, muitas
   * tentativas ao mesmo tempo não passam do limite. O sucesso zera a conta.
   */
  async tentar<T>(chaves: string[], conferir: () => Promise<T | null>): Promise<T | null> {
    for (const chave of chaves) {
      const [{ falhas }] = await this.banco.query(
        `INSERT INTO login_attempts AS t (chave, falhas, ultima_falha) VALUES ($1, 1, now())
         ON CONFLICT (chave) DO UPDATE SET
           falhas = CASE WHEN t.bloqueado_ate > now() THEN t.falhas + 1
                         WHEN t.ultima_falha < now() - interval '15 minutes'
                           OR t.bloqueado_ate IS NOT NULL THEN 1
                         ELSE t.falhas + 1 END,
           bloqueado_ate = CASE WHEN t.bloqueado_ate > now() THEN t.bloqueado_ate
                                WHEN t.ultima_falha >= now() - interval '15 minutes'
                                  AND t.bloqueado_ate IS NULL AND t.falhas + 1 >= $2
                                THEN now() + interval '15 minutes' END,
           ultima_falha = now()
         RETURNING falhas`,
        [chave, MAX_FALHAS],
      );
      if (falhas > MAX_FALHAS) {
        throw new ErroApp(
          429,
          'muitas_tentativas',
          'Muitas tentativas erradas. Tente de novo em 15 minutos',
        );
      }
    }
    const resultado = await conferir();
    if (resultado !== null) {
      await this.banco.getRepository(TentativaLogin).delete({ chave: In(chaves) });
    }
    return resultado;
  }
}
