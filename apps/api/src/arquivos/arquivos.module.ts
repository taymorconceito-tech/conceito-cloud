import {
  Logger,
  Module,
  type OnModuleDestroy,
  type OnModuleInit,
  type OnApplicationBootstrap,
} from '@nestjs/common';
import { AcessoModule } from '../acesso/acesso.module.js';
import { ArquivosController } from './arquivos.controller.js';
import { ArvoreService } from './arvore.service.js';
import { ConteudoService } from './conteudo.service.js';
import { DiscoService } from './disco.service.js';
import { EnvioTusService } from './envio-tus.service.js';
import { EspacosService } from './espacos.service.js';
import { LimpezaService } from './limpeza.service.js';
import { LixeiraService } from './lixeira.service.js';
import { MudancasService } from './mudancas.service.js';
import { ReconciliacaoService } from './reconciliacao.service.js';
import { TransacaoService } from './transacao.service.js';

const HORA = 3_600_000;

@Module({
  imports: [AcessoModule],
  controllers: [ArquivosController],
  providers: [
    DiscoService,
    TransacaoService,
    EspacosService,
    ArvoreService,
    ConteudoService,
    LixeiraService,
    MudancasService,
    ReconciliacaoService,
    LimpezaService,
    EnvioTusService,
  ],
  exports: [DiscoService, EspacosService, ArvoreService, ConteudoService, LixeiraService],
})
export class ArquivosModule implements OnModuleInit, OnApplicationBootstrap, OnModuleDestroy {
  private readonly log = new Logger(ArquivosModule.name);
  private relogio?: NodeJS.Timeout;
  private rotina: Promise<void> = Promise.resolve();

  constructor(
    private readonly reconciliacao: ReconciliacaoService,
    private readonly limpeza: LimpezaService,
    private readonly envios: EnvioTusService,
  ) {}

  onModuleInit(): Promise<void> {
    return this.reconciliacao.prepararDisco();
  }

  /** Em segundo plano, para milhares de arquivos não atrasarem a subida. */
  onApplicationBootstrap(): void {
    const rodar = (reconciliar: boolean) => {
      this.rotina = this.rotina
        .then(async () => {
          if (reconciliar) await this.reconciliacao.executar();
          await this.limpeza.executar();
          await this.envios.limparVencidos();
        })
        .catch((e) => this.log.error({ err: e }, 'Falha na rotina de manutenção'));
    };
    rodar(true);
    this.relogio = setInterval(() => rodar(false), HORA);
    this.relogio.unref();
  }

  async onModuleDestroy(): Promise<void> {
    clearInterval(this.relogio);
    await this.rotina;
  }
}
