import 'reflect-metadata';
import { NestFactory } from '@nestjs/core';
import type { NestExpressApplication } from '@nestjs/platform-express';
import { AppModule } from './app.module.js';
import type { Ambiente } from './config/ambiente.js';
import { AMBIENTE } from './config/configuracao.module.js';
import { configurarApp } from './configurar-app.js';

const app = await NestFactory.create<NestExpressApplication>(AppModule, { bufferLogs: true });
configurarApp(app);
await app.listen(app.get<Ambiente>(AMBIENTE).PORT, '0.0.0.0');
