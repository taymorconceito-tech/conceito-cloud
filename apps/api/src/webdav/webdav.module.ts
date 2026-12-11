import { Module } from '@nestjs/common';
import { AcessoModule } from '../acesso/acesso.module.js';
import { ArquivosModule } from '../arquivos/arquivos.module.js';
import { WebdavService } from './webdav.service.js';

@Module({ imports: [AcessoModule, ArquivosModule], providers: [WebdavService] })
export class WebdavModule {}
