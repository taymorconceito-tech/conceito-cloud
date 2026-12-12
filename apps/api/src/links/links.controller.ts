import {
  Body,
  Controller,
  Delete,
  Get,
  Header,
  HttpCode,
  Param,
  Post,
  Req,
  Res,
} from '@nestjs/common';
import type { LinkCriado, LinkResumo } from '@conceito/shared';
import type { Request, Response } from 'express';
import { z } from 'zod';
import { Public, SomenteSessao, UsuarioAtual } from '../acesso/decoradores.js';
import { ArvoreService } from '../arquivos/arvore.service.js';
import { DiscoService } from '../arquivos/disco.service.js';
import { enviarArquivo } from '../arquivos/download.js';
import { enviarZip } from '../arquivos/zip.js';
import type { LinkTemporario, No, Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { validar } from '../comum/zod.pipe.js';
import { esc } from '../webdav/xml.js';
import { LinksService } from './links.service.js';
import { pagina } from './pagina.js';

const id = validar(z.uuid());
const corpoLink = z.object({
  horas: z.number().int().min(1).default(24),
  senha: z.string().min(6, 'use pelo menos 6 caracteres').max(200).optional(),
});

const resumir = (l: LinkTemporario, nome: string): LinkResumo => ({
  id: l.id,
  nome,
  criadoEm: l.criadoEm.toISOString(),
  expiraEm: l.expiraEm.toISOString(),
  comSenha: l.senhaHash !== null,
  downloads: l.downloads,
});

@SomenteSessao()
@Controller()
export class LinksController {
  constructor(private readonly links: LinksService) {}

  @Post('itens/:id/links')
  async criar(
    @UsuarioAtual() u: Usuario,
    @Param('id', id) itemId: string,
    @Body(validar(corpoLink)) c: z.infer<typeof corpoLink>,
  ): Promise<LinkCriado> {
    const { link, no, url } = await this.links.criar(u, itemId, c.horas, c.senha);
    return { ...resumir(link, no.nome), url };
  }

  @Get('links')
  async listar(@UsuarioAtual() u: Usuario): Promise<LinkResumo[]> {
    return (await this.links.listar(u)).map(({ link, nome }) => resumir(link, nome));
  }

  @Delete('links/:id')
  @HttpCode(204)
  revogar(@UsuarioAtual() u: Usuario, @Param('id', id) linkId: string): Promise<void> {
    return this.links.revogar(u, linkId);
  }
}

const DATA = new Intl.DateTimeFormat('pt-BR', {
  dateStyle: 'short',
  timeStyle: 'short',
  timeZone: 'America/Sao_Paulo',
});
const COOKIE = '__Secure-link';

/** Único controlador que responde para fora da rede privada (porta 8443, só `/s/*`). */
@Public()
@Controller('s')
export class LinkPublicoController {
  constructor(
    private readonly links: LinksService,
    private readonly arvore: ArvoreService,
    private readonly disco: DiscoService,
  ) {}

  @Get(':token')
  ver(@Param('token') token: string, @Req() req: Request, @Res() res: Response) {
    return this.comPagina(res, async () => {
      const { link, no } = await this.links.abrir(token);
      const liberado = this.links.passou(link, cookie(req));
      this.html(res, 200, no.nome, this.corpo(token, link, no, liberado));
    });
  }

  @Post(':token/senha')
  senha(
    @Param('token') token: string,
    @Body() corpo: { senha?: unknown } | undefined,
    @Req() req: Request,
    @Res() res: Response,
  ) {
    return this.comPagina(res, async () => {
      const { link, no } = await this.links.abrir(token);
      const senha = typeof corpo?.senha === 'string' ? corpo.senha.slice(0, 200) : '';
      if (!(await this.links.conferirSenha(link, senha, req.ip ?? ''))) {
        this.html(res, 401, no.nome, this.corpo(token, link, no, false, 'Senha incorreta.'));
        return;
      }
      if (link.senhaHash) {
        res.cookie(COOKIE, this.links.passe(link), {
          httpOnly: true,
          secure: true,
          sameSite: 'lax',
          path: `/s/${token}`,
          expires: link.expiraEm,
        });
      }
      res.redirect(303, `/s/${token}`);
    });
  }

  @Get(':token/baixar')
  baixar(@Param('token') token: string, @Req() req: Request, @Res() res: Response) {
    return this.comPagina(res, async () => {
      const { link, no } = await this.links.abrir(token);
      if (!this.links.passou(link, cookie(req))) {
        res.redirect(303, `/s/${token}`);
        return;
      }
      res.setHeader('Referrer-Policy', 'no-referrer');
      res.setHeader('X-Robots-Tag', 'noindex');
      // Retomadas e vídeos pedem vários trechos: conta só o começo.
      if (req.method === 'GET' && /^(bytes=0-|$)/.test(req.headers.range ?? '')) {
        await this.links.registrarDownload(link, req.ip, req.headers['user-agent']);
      }
      if (no.tipo === 'pasta') return enviarZip(res, no, this.arvore, this.disco);
      const absoluto = await this.arvore.absolutoDoNo(no);
      await this.disco.conferirSemLinks(absoluto);
      const { nome, etag, mtime, tamanho } = no;
      await enviarArquivo(res, { absoluto, nome, etag, mtime, tamanho });
    });
  }

  private corpo(token: string, link: LinkTemporario, no: No, liberado: boolean, erro = ''): string {
    // Antes da senha, nem o nome do arquivo aparece.
    if (!liberado) {
      return `<h1>Este link tem senha</h1><p>${erro || 'Peça a senha a quem enviou o link.'}</p>
<form method="post" action="/s/${esc(token)}/senha"><label>Senha<input type="password" name="senha" required autofocus></label>
<button class="b">Continuar</button></form>`;
    }
    const oque = no.tipo === 'pasta' ? 'Pasta, baixada como .zip' : tamanho(no.tamanho);
    return `<h1>${esc(no.nome)}</h1><p>${oque}. Disponível até ${DATA.format(link.expiraEm)}.</p>
<a class="b" href="/s/${esc(token)}/baixar">Baixar</a>`;
  }

  private html(res: Response, status: number, titulo: string, corpo: string): void {
    res
      .status(status)
      .set({
        'Content-Type': 'text/html; charset=utf-8',
        'Content-Security-Policy':
          "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'",
        'Referrer-Policy': 'no-referrer',
        'X-Robots-Tag': 'noindex',
        'X-Content-Type-Options': 'nosniff',
        'Cache-Control': 'no-store',
      })
      .send(pagina(corpo.includes('tem senha') ? 'Conceito Cloud' : titulo, corpo));
  }

  /** Erros viram uma página legível, não JSON. */
  private async comPagina(res: Response, fn: () => Promise<void>): Promise<void> {
    try {
      await fn();
    } catch (e) {
      if (!(e instanceof ErroApp) || res.headersSent) throw e;
      this.html(
        res,
        e.getStatus(),
        'Conceito Cloud',
        `<h1>${esc(e.message)}</h1><p>Peça um novo a quem enviou.</p>`,
      );
    }
  }
}

const cookie = (req: Request): unknown => (req.cookies as Record<string, unknown>)?.[COOKIE];

function tamanho(bytes: number): string {
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  for (; bytes >= 1024 && i < u.length - 1; i++) bytes /= 1024;
  return `${bytes.toLocaleString('pt-BR', { maximumFractionDigits: 1 })} ${u[i]}`;
}

/** Só para o `funil`, pela rede interna do compose. */
@Public()
@Controller('internal/links')
export class LinksInternoController {
  constructor(private readonly links: LinksService) {}

  @Get('ativos')
  @Header('Cache-Control', 'no-store')
  async ativos(@Req() req: Request): Promise<{ ativos: boolean }> {
    // O nginx não repassa esta rota. Se um dia repassar, este cabeçalho denuncia.
    if (req.headers['x-forwarded-for']) throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');
    return { ativos: await this.links.haAtivos() };
  }
}
