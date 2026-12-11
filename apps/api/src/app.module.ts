import { Module } from '@nestjs/common';
import { ConfigModule, ConfigService } from '@nestjs/config';
import { TypeOrmModule } from '@nestjs/typeorm';
import { LoggerModule } from 'nestjs-pino';
import { opcoesDoBanco } from './banco/opcoes.js';
import { validarAmbiente, type Ambiente } from './config/ambiente.js';
import { opcoesDeLog } from './config/logs.js';
import { SaudeController } from './saude/saude.controller.js';

@Module({
  imports: [
    // As variáveis vêm do compose (ou do shell nos testes); a api não lê .env do disco.
    ConfigModule.forRoot({ isGlobal: true, ignoreEnvFile: true, validate: validarAmbiente }),
    LoggerModule.forRootAsync({
      inject: [ConfigService],
      useFactory: (c: ConfigService<Ambiente, true>) =>
        opcoesDeLog(c.get('LOG_LEVEL', { infer: true })),
    }),
    TypeOrmModule.forRootAsync({
      inject: [ConfigService],
      useFactory: (c: ConfigService<Ambiente, true>) =>
        opcoesDoBanco({
          DB_HOST: c.get('DB_HOST', { infer: true }),
          DB_PORT: c.get('DB_PORT', { infer: true }),
          DB_USER: c.get('DB_USER', { infer: true }),
          DB_PASSWORD: c.get('DB_PASSWORD', { infer: true }),
          DB_NAME: c.get('DB_NAME', { infer: true }),
        }),
    }),
  ],
  controllers: [SaudeController],
})
export class AppModule {}
