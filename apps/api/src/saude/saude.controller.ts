import { Controller, Get } from '@nestjs/common';
import type { RespostaSaude } from '@conceito/shared';
import { DataSource } from 'typeorm';

@Controller('health')
export class SaudeController {
  constructor(private readonly banco: DataSource) {}

  @Get()
  async verificar(): Promise<RespostaSaude> {
    await this.banco.query('SELECT 1');
    return { status: 'ok' };
  }
}
