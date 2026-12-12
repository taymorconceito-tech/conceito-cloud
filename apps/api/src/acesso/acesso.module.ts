import { Module } from '@nestjs/common';
import { APP_GUARD } from '@nestjs/core';
import { AcessoController } from './acesso.controller.js';
import { AcessoGuard } from './acesso.guard.js';
import { ComputadoresService } from './computadores.service.js';
import { EmergenciaService } from './emergencia.service.js';
import { LimiteService } from './limite.service.js';
import { SenhasAppService } from './senhas-app.service.js';
import { SessoesService } from './sessoes.service.js';
import { UsuariosService } from './usuarios.service.js';
import { VerificadorDeToken, VerificadorFirebase } from './verificador-firebase.js';

@Module({
  controllers: [AcessoController],
  providers: [
    UsuariosService,
    SessoesService,
    LimiteService,
    EmergenciaService,
    SenhasAppService,
    ComputadoresService,
    AcessoGuard,
    { provide: VerificadorDeToken, useClass: VerificadorFirebase },
    { provide: APP_GUARD, useExisting: AcessoGuard },
  ],
  exports: [AcessoGuard, LimiteService, UsuariosService],
})
export class AcessoModule {}
