import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import type { SituacaoDoBackup } from '@conceito/shared';
import { Controller, Get, Inject } from '@nestjs/common';
import type { Ambiente } from '../config/ambiente.js';
import { AMBIENTE } from '../config/configuracao.module.js';

const EM_DIA_MS = 48 * 3_600_000;
const emTexto = (ms: number | null) => (ms === null ? null : new Date(ms).toISOString());

/** O que o serviço de backup anotou (deploy/backup/backup.sh). O app do celular só apaga com base nisto. */
@Controller('backup')
export class BackupController {
  constructor(@Inject(AMBIENTE) private readonly env: Ambiente) {}

  @Get()
  async situacao(): Promise<SituacaoDoBackup> {
    const ligado = this.env.PERFIS.split(',').some((p) => p.trim() === 'backup');
    const [inicio, fim, destino, falhou] = await Promise.all([
      this.data('inicio'),
      this.data('backup'),
      this.ler('destino'),
      this.ler('falhou'),
    ]);
    const agora = Date.now();
    return {
      ligado,
      // O endereço do outro servidor não interessa a quem só usa a nuvem.
      destino: destino ? (destino.startsWith('sftp:') ? 'servidor' : 'disco') : null,
      inicio: emTexto(inicio),
      fim: emTexto(fim),
      falhou: falhou !== null,
      emDia: ligado && inicio !== null && fim !== null && agora - fim < EM_DIA_MS,
      agora: new Date(agora).toISOString(),
    };
  }

  private async ler(nome: string): Promise<string | null> {
    if (!this.env.BACKUP_ESTADO) return null;
    return readFile(join(this.env.BACKUP_ESTADO, nome), 'utf8').then(
      (t) => t.trim(),
      () => null,
    );
  }

  /** Em milissegundos. Zero quer dizer nunca: o backup mudou de lugar. */
  private async data(nome: string): Promise<number | null> {
    const texto = await this.ler(nome);
    return texto && /^\d{1,11}$/.test(texto) ? Number(texto) * 1000 || null : null;
  }
}
