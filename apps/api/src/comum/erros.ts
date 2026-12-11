import {
  Catch,
  HttpException,
  Logger,
  type ArgumentsHost,
  type ExceptionFilter,
} from '@nestjs/common';
import type { ErroApi } from '@conceito/shared';
import type { Response } from 'express';

/** Erro esperado, com código estável para os clientes e mensagem para pessoas. */
export class ErroApp extends HttpException {
  constructor(
    status: number,
    readonly code: string,
    message: string,
    readonly details?: unknown,
  ) {
    super({ code, message, ...(details === undefined ? {} : { details }) }, status);
  }
}

@Catch()
export class FiltroDeErros implements ExceptionFilter {
  private readonly log = new Logger('Erros');

  catch(erro: unknown, host: ArgumentsHost): void {
    const res = host.switchToHttp().getResponse<Response>();
    const { status, corpo } = this.traduzir(erro);
    if (status >= 500) this.log.error(erro);
    // Um download que falha no meio já mandou os cabeçalhos: só resta cortar a conexão.
    if (res.headersSent) {
      res.destroy();
      return;
    }
    res.status(status).json(corpo);
  }

  private traduzir(erro: unknown): { status: number; corpo: ErroApi } {
    if (erro instanceof ErroApp) {
      return { status: erro.getStatus(), corpo: erro.getResponse() as ErroApi };
    }
    if (erro instanceof HttpException) {
      const status = erro.getStatus();
      return { status, corpo: { code: `http_${status}`, message: erro.message } };
    }
    const codigo = (erro as NodeJS.ErrnoException | null)?.code;
    if (codigo === 'ENAMETOOLONG') {
      return { status: 400, corpo: { code: 'nome_invalido', message: 'O caminho é longo demais' } };
    }
    if (codigo === 'ENOSPC') {
      return { status: 507, corpo: { code: 'sem_espaco', message: 'Não há espaço no servidor' } };
    }
    return { status: 500, corpo: { code: 'erro_interno', message: 'Erro interno do servidor' } };
  }
}
