import { Body, Controller, Delete, Get, HttpCode, Param, Post, Req, Res } from '@nestjs/common';
import type {
  CodigoDoComputador,
  SenhaAppCriada,
  SenhaAppResumo,
  SessaoResumo,
  UsuarioLogado,
} from '@conceito/shared';
import type { Request, Response } from 'express';
import { z } from 'zod';
import type { SenhaApp, Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { validar } from '../comum/zod.pipe.js';
import { exigirCsrf } from './acesso.guard.js';
import { Acesso, Public, SomenteSessao, UsuarioAtual, type Autenticado } from './decoradores.js';
import { ComputadoresService } from './computadores.service.js';
import { EmergenciaService } from './emergencia.service.js';
import { SenhasAppService } from './senhas-app.service.js';
import { COOKIE_SESSAO, SessoesService } from './sessoes.service.js';
import { UsuariosService } from './usuarios.service.js';
import { VerificadorDeToken } from './verificador-firebase.js';

const corpoSessao = z.object({ idToken: z.string().min(1).max(10_000) });
const corpoEmergencia = z.object({
  email: z.string().min(1).max(320),
  senha: z.string().min(1).max(1000),
});
const corpoSenhaApp = z.object({ nome: z.string().trim().min(1).max(100) });
const corpoComputador = corpoSenhaApp.extend({
  desafio: z.string().regex(/^[\w-]{43}$/),
});
const corpoTroca = z.object({
  codigo: z.string().min(1).max(100),
  verificador: z.string().min(43).max(128),
});
const uuid = z.uuid();

/** Um login do Google mais velho que isto não vira sessão: limita o uso de um token vazado. */
const IDADE_MAXIMA_LOGIN = 10 * 60_000;

@Controller('auth')
export class AcessoController {
  constructor(
    private readonly verificador: VerificadorDeToken,
    private readonly usuarios: UsuariosService,
    private readonly sessoes: SessoesService,
    private readonly emergencia: EmergenciaService,
    private readonly senhasApp: SenhasAppService,
    private readonly computadores: ComputadoresService,
  ) {}

  @Public()
  @Post('session')
  @HttpCode(200)
  async entrar(
    @Body(validar(corpoSessao)) corpo: z.infer<typeof corpoSessao>,
    @Req() req: Request,
    @Res({ passthrough: true }) res: Response,
  ): Promise<UsuarioLogado> {
    exigirCsrf(req);
    const id = await this.verificador.verificar(corpo.idToken);
    if (Date.now() - id.autenticadoEm.getTime() > IDADE_MAXIMA_LOGIN) {
      throw new ErroApp(401, 'login_antigo', 'Entre com o Google de novo');
    }
    const usuario =
      id.email && id.emailVerificado && id.provedor === 'google.com'
        ? await this.usuarios.porEmail(id.email)
        : null;
    // Mesma resposta para todos os motivos: não revela quem está na lista.
    if (!usuario || !(await this.usuarios.vincularFirebase(usuario, id.uid))) {
      throw new ErroApp(403, 'acesso_nao_autorizado', 'Esta conta não tem acesso');
    }
    return this.abrirSessao(usuario, req, res);
  }

  @Public()
  @Post('emergencia')
  @HttpCode(200)
  async entrarEmergencia(
    @Body(validar(corpoEmergencia)) corpo: z.infer<typeof corpoEmergencia>,
    @Req() req: Request,
    @Res({ passthrough: true }) res: Response,
  ): Promise<UsuarioLogado> {
    exigirCsrf(req);
    const usuario = await this.emergencia.entrar(corpo.email, corpo.senha, req.ip ?? '');
    return this.abrirSessao(usuario, req, res);
  }

  @Get('session')
  atual(@UsuarioAtual() usuario: Usuario): UsuarioLogado {
    return paraCliente(usuario);
  }

  @SomenteSessao()
  @Post('logout')
  @HttpCode(204)
  async sair(
    @Acesso() acesso: Autenticado,
    @Res({ passthrough: true }) res: Response,
  ): Promise<void> {
    await this.sessoes.encerrar(acesso.usuario.id, acesso.sessaoId!);
    const { maxAge: _, ...opcoes } = this.sessoes.opcoesDoCookie();
    res.clearCookie(COOKIE_SESSAO, opcoes);
  }

  @SomenteSessao()
  @Get('sessoes')
  async listarSessoes(@Acesso() acesso: Autenticado): Promise<SessaoResumo[]> {
    return (await this.sessoes.listar(acesso.usuario.id)).map((s) => ({
      id: s.id,
      criadaEm: s.criadoEm.toISOString(),
      ultimoUso: s.ultimoUso.toISOString(),
      navegador: s.userAgent,
      ip: s.ip,
      atual: s.id === acesso.sessaoId,
    }));
  }

  @SomenteSessao()
  @Delete('sessoes/:id')
  @HttpCode(204)
  async encerrarSessao(@UsuarioAtual() u: Usuario, @Param('id', validar(uuid)) id: string) {
    if (!(await this.sessoes.encerrar(u.id, id))) throw naoEncontrado();
  }

  @SomenteSessao()
  @Get('senhas-app')
  async listarSenhas(@UsuarioAtual() u: Usuario): Promise<SenhaAppResumo[]> {
    return (await this.senhasApp.listar(u.id)).map(resumirSenha);
  }

  @SomenteSessao()
  @Post('senhas-app')
  async criarSenha(
    @UsuarioAtual() u: Usuario,
    @Body(validar(corpoSenhaApp)) corpo: z.infer<typeof corpoSenhaApp>,
  ): Promise<SenhaAppCriada> {
    const { registro, senha } = await this.senhasApp.criar(u.id, corpo.nome);
    return { ...resumirSenha(registro), usuario: u.email, senha };
  }

  @SomenteSessao()
  @Delete('senhas-app/:id')
  @HttpCode(204)
  async revogarSenha(@UsuarioAtual() u: Usuario, @Param('id', validar(uuid)) id: string) {
    if (!(await this.senhasApp.revogar(u.id, id))) throw naoEncontrado();
  }

  /** A pessoa, no navegador, deixa o programa do computador usar a conta dela. */
  @SomenteSessao()
  @Post('computador')
  @HttpCode(200)
  autorizarComputador(
    @UsuarioAtual() u: Usuario,
    @Body(validar(corpoComputador)) corpo: z.infer<typeof corpoComputador>,
  ): CodigoDoComputador {
    return { codigo: this.computadores.autorizar(u, corpo.desafio, corpo.nome) };
  }

  /** O programa troca o código pela senha de app dele. */
  @Public()
  @Post('computador/trocar')
  async trocarCodigo(
    @Body(validar(corpoTroca)) corpo: z.infer<typeof corpoTroca>,
    @Req() req: Request,
  ): Promise<SenhaAppCriada> {
    exigirCsrf(req);
    const r = await this.computadores.resgatar(corpo.codigo, corpo.verificador);
    if (!r) throw new ErroApp(400, 'codigo_invalido', 'Este pedido não vale mais. Tente de novo');
    const { registro, senha } = await this.senhasApp.criar(r.usuario.id, r.nome);
    return { ...resumirSenha(registro), usuario: r.usuario.email, senha };
  }

  private async abrirSessao(u: Usuario, req: Request, res: Response): Promise<UsuarioLogado> {
    const token = await this.sessoes.criar(u, {
      ip: req.ip,
      userAgent: req.headers['user-agent'],
    });
    res.cookie(COOKIE_SESSAO, token, this.sessoes.opcoesDoCookie());
    return paraCliente(u);
  }
}

const naoEncontrado = () => new ErroApp(404, 'nao_encontrado', 'Não encontrado');

const paraCliente = (u: Usuario): UsuarioLogado => ({
  id: u.id,
  email: u.email,
  nome: u.nome,
  papel: u.papel,
});

const resumirSenha = (s: SenhaApp): SenhaAppResumo => ({
  id: s.id,
  nome: s.nome,
  criadaEm: s.criadoEm.toISOString(),
  ultimoUso: s.ultimoUso?.toISOString() ?? null,
});
