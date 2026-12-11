import 'reflect-metadata';
import { ConfigService } from '@nestjs/config';
import { NestFactory } from '@nestjs/core';
import type { NestExpressApplication } from '@nestjs/platform-express';
import { AppModule } from './app.module.js';
import type { Ambiente } from './config/ambiente.js';
import { configurarApp } from './configurar-app.js';

const app = await NestFactory.create<NestExpressApplication>(AppModule, { bufferLogs: true });
configurarApp(app);
const config = app.get<ConfigService<Ambiente, true>>(ConfigService);
await app.listen(config.get('PORT', { infer: true }), '0.0.0.0');
