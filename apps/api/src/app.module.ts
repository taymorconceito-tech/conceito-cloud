import { Module } from '@nestjs/common';
import { APP_FILTER } from '@nestjs/core';
import { TypeOrmModule } from '@nestjs/typeorm';
import { LoggerModule } from 'nestjs-pino';
import { AcessoModule } from './acesso/acesso.module.js';
import { ArquivosModule } from './arquivos/arquivos.module.js';
import { opcoesDoBanco } from './banco/opcoes.js';
import { FiltroDeErros } from './comum/erros.js';
import type { Ambiente } from './config/ambiente.js';
import { AMBIENTE, ConfiguracaoModule } from './config/configuracao.module.js';
import { opcoesDeLog } from './config/logs.js';
import { LinksModule } from './links/links.module.js';
import { BackupController } from './saude/backup.controller.js';
import { SaudeController } from './saude/saude.controller.js';
import { WebdavModule } from './webdav/webdav.module.js';

@Module({
  imports: [
    ConfiguracaoModule,
    LoggerModule.forRootAsync({
      inject: [AMBIENTE],
      useFactory: (env: Ambiente) => opcoesDeLog(env.LOG_LEVEL),
    }),
    TypeOrmModule.forRootAsync({ inject: [AMBIENTE], useFactory: opcoesDoBanco }),
    AcessoModule,
    ArquivosModule,
    WebdavModule,
    LinksModule,
  ],
  controllers: [SaudeController, BackupController],
  providers: [{ provide: APP_FILTER, useClass: FiltroDeErros }],
})
export class AppModule {}
