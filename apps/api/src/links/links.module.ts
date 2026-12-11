import { Module } from '@nestjs/common';
import { AcessoModule } from '../acesso/acesso.module.js';
import { ArquivosModule } from '../arquivos/arquivos.module.js';
import {
  LinkPublicoController,
  LinksController,
  LinksInternoController,
} from './links.controller.js';
import { LinksService } from './links.service.js';

@Module({
  imports: [AcessoModule, ArquivosModule],
  controllers: [LinksController, LinkPublicoController, LinksInternoController],
  providers: [LinksService],
})
export class LinksModule {}
