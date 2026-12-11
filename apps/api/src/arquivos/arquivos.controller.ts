import {
  Body,
  Controller,
  Delete,
  Get,
  HttpCode,
  Param,
  Patch,
  Post,
  Query,
  Res,
} from '@nestjs/common';
import type {
  EspacoResumo,
  Item,
  ItemDaLixeira,
  ItemEncontrado,
  PaginaDeItens,
  PaginaDeMudancas,
  UsoDoDisco,
  VersaoResumo,
} from '@conceito/shared';
import type { Response } from 'express';
import { z } from 'zod';
import { UsuarioAtual } from '../acesso/decoradores.js';
import type { Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { validar } from '../comum/zod.pipe.js';
import { ArvoreService, paraItem } from './arvore.service.js';
import { ConteudoService } from './conteudo.service.js';
import { DiscoService } from './disco.service.js';
import { enviarArquivo } from './download.js';
import { enviarZip } from './zip.js';
import { EspacosService } from './espacos.service.js';
import { LixeiraService } from './lixeira.service.js';
import { MudancasService } from './mudancas.service.js';
import { ReconciliacaoService } from './reconciliacao.service.js';

const id = validar(z.uuid());
const nome = z.string().min(1).max(1000);
const local = z.object({ espacoId: z.uuid(), pastaId: z.uuid().nullable() });
const consultaLista = z.object({
  pasta: z.uuid().optional(),
  cursor: z.string().max(2000).optional(),
  limite: z.coerce.number().int().min(1).max(500).default(200),
});
const corpoPasta = z.object({ nome, pastaId: z.uuid().nullable().default(null) });
const corpoMover = z
  .object({ nome: nome.optional(), local: local.optional() })
  .refine((c) => c.nome !== undefined || c.local !== undefined, 'informe nome ou local');
const corpoCopiar = z.object({ local, nome: nome.optional() });
const consultaBusca = z.object({ q: z.string().trim().min(1).max(200) });
const consultaMudancas = z.object({
  since: z.coerce.number().int().min(0).optional(),
  limite: z.coerce.number().int().min(1).max(1000).default(500),
});
const consultaConteudo = z.object({ abrir: z.literal('1').optional() });
const consultaExcluir = z.object({ etag: z.string().max(200).optional() });
const corpoReconciliar = z.object({ forcar: z.boolean().default(false) });

@Controller()
export class ArquivosController {
  constructor(
    private readonly espacos: EspacosService,
    private readonly arvore: ArvoreService,
    private readonly conteudo: ConteudoService,
    private readonly lixeira: LixeiraService,
    private readonly mudancas: MudancasService,
    private readonly reconciliacao: ReconciliacaoService,
    private readonly disco: DiscoService,
  ) {}

  @Get('espacos')
  async listarEspacos(@UsuarioAtual() u: Usuario): Promise<EspacoResumo[]> {
    return (await this.espacos.doUsuario(u)).map((e) => ({
      id: e.id,
      tipo: e.tipo,
      nome: e.tipo === 'empresa' ? 'Empresa' : 'Pessoal',
    }));
  }

  @Get('disco')
  async uso(): Promise<UsoDoDisco> {
    const { total, livre } = await this.disco.espaco();
    return { total, livre, alerta: livre < total * 0.15 };
  }

  @Get('espacos/:id/itens')
  listar(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) espacoId: string,
    @Query(validar(consultaLista)) q: z.infer<typeof consultaLista>,
  ): Promise<PaginaDeItens> {
    return this.arvore.listar(u, { espacoId, pastaId: q.pasta ?? null }, q.cursor, q.limite);
  }

  @Post('espacos/:id/pastas')
  async criarPasta(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) espacoId: string,
    @Body(validar(corpoPasta)) c: z.infer<typeof corpoPasta>,
  ): Promise<Item> {
    return paraItem(await this.arvore.criarPasta(u, { espacoId, pastaId: c.pastaId }, c.nome));
  }

  @Get('busca')
  buscar(
    @UsuarioAtual() u: Usuario,
    @Query(validar(consultaBusca)) { q }: z.infer<typeof consultaBusca>,
  ): Promise<ItemEncontrado[]> {
    return this.arvore.buscar(u, q);
  }

  @Get('itens/:id')
  async obter(@UsuarioAtual() u: Usuario, @Param('id', id) itemId: string): Promise<Item> {
    return paraItem(await this.arvore.obter(u, itemId));
  }

  @Patch('itens/:id')
  async mover(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
    @Body(validar(corpoMover)) c: z.infer<typeof corpoMover>,
  ): Promise<Item> {
    return paraItem(await this.arvore.mover(u, itemId, c));
  }

  @Post('itens/:id/copiar')
  async copiar(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
    @Body(validar(corpoCopiar)) c: z.infer<typeof corpoCopiar>,
  ): Promise<Item> {
    return paraItem(await this.arvore.copiar(u, itemId, c.local, c.nome));
  }

  @Delete('itens/:id')
  @HttpCode(204)
  async excluir(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
    @Query(validar(consultaExcluir)) q: z.infer<typeof consultaExcluir>,
  ): Promise<void> {
    await this.lixeira.excluir(u, itemId, q.etag);
  }

  @Get('itens/:id/conteudo')
  async baixar(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
    @Query(validar(consultaConteudo)) q: z.infer<typeof consultaConteudo>,
    @Res() res: Response,
  ): Promise<void> {
    const no = await this.arvore.obter(u, itemId);
    if (no.tipo === 'pasta') return enviarZip(res, no, this.arvore, this.disco);
    const absoluto = await this.arvore.absolutoDoNo(no);
    await this.disco.conferirSemLinks(absoluto);
    await enviarArquivo(
      res,
      { absoluto, nome: no.nome, etag: no.etag, mtime: no.mtime, tamanho: no.tamanho },
      q.abrir === '1',
    );
  }

  @Get('itens/:id/versoes')
  async versoes(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
  ): Promise<VersaoResumo[]> {
    return (await this.conteudo.versoes(u, itemId)).map((v) => ({
      id: v.id,
      numero: v.n,
      tamanho: v.tamanho,
      mtime: v.mtime.toISOString(),
      guardadaEm: v.criadoEm.toISOString(),
    }));
  }

  @Get('itens/:id/versoes/:versao/conteudo')
  async baixarVersao(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
    @Param('versao', id) versaoId: string,
    @Res() res: Response,
  ): Promise<void> {
    const { no, v } = await this.conteudo.versao(u, itemId, versaoId);
    const absoluto = this.disco.absoluto(v.caminho);
    await enviarArquivo(res, {
      absoluto,
      nome: no.nome,
      etag: v.sha256,
      mtime: v.mtime,
      tamanho: v.tamanho,
    });
  }

  @Post('itens/:id/versoes/:versao/restaurar')
  @HttpCode(200)
  async restaurarVersao(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
    @Param('versao', id) versaoId: string,
  ): Promise<Item> {
    return paraItem(await this.conteudo.restaurarVersao(u, itemId, versaoId));
  }

  @Get('lixeira')
  async listarLixeira(@UsuarioAtual() u: Usuario): Promise<ItemDaLixeira[]> {
    return (await this.lixeira.listar(u)).map((i) => ({
      id: i.id,
      espacoId: i.spaceId,
      nome: i.no.nome,
      tipo: i.no.tipo,
      tamanho: i.no.tamanho,
      caminhoOriginal: i.caminhoOriginal,
      excluidoEm: i.excluidoEm.toISOString(),
    }));
  }

  @Post('lixeira/:id/restaurar')
  @HttpCode(200)
  async restaurar(@UsuarioAtual() u: Usuario, @Param('id', id) itemId: string): Promise<Item> {
    return paraItem(await this.lixeira.restaurar(u, itemId));
  }

  @Delete('lixeira/:id')
  @HttpCode(204)
  expurgar(@UsuarioAtual() u: Usuario, @Param('id', id) itemId: string): Promise<void> {
    return this.lixeira.expurgar(u, itemId);
  }

  @Delete('espacos/:id/lixeira')
  async esvaziar(@UsuarioAtual() u: Usuario, @Param('id', id) espacoId: string) {
    return { apagados: await this.lixeira.esvaziar(u, espacoId) };
  }

  @Get('changes')
  mudancasDesde(
    @UsuarioAtual() u: Usuario,
    @Query(validar(consultaMudancas)) q: z.infer<typeof consultaMudancas>,
  ): Promise<PaginaDeMudancas> {
    return this.mudancas.desde(u, q.since ?? null, q.limite);
  }

  @Post('admin/reconciliar')
  @HttpCode(200)
  reconciliar(
    @UsuarioAtual() u: Usuario,
    @Body(validar(corpoReconciliar)) c: z.infer<typeof corpoReconciliar>,
  ) {
    if (u.papel !== 'admin') throw new ErroApp(403, 'so_admin', 'Só o administrador pode');
    return this.reconciliacao.executar(c.forcar);
  }
}
