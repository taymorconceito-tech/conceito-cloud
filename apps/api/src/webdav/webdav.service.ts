import { text } from 'node:stream/consumers';
import { Injectable, Logger } from '@nestjs/common';
import type { NextFunction, Request, Response } from 'express';
import { AcessoGuard, lerBasic } from '../acesso/acesso.guard.js';
import { ArvoreService, type Local } from '../arquivos/arvore.service.js';
import { ConteudoService, type EtagEsperada } from '../arquivos/conteudo.service.js';
import { DiscoService, FOLGA, semEspaco } from '../arquivos/disco.service.js';
import { enviarArquivo, tipoSeguro } from '../arquivos/download.js';
import { EspacosService } from '../arquivos/espacos.service.js';
import { LixeiraService } from '../arquivos/lixeira.service.js';
import { chaveDoNome } from '../arquivos/nomes.js';
import type { Espaco, No, Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import { Bloqueios, lerPrazo, lerTokens, type Bloqueio } from './bloqueios.js';
import { CABECALHO_XML, esc, lerProppatch } from './xml.js';

export const ROTA_DAV = '/dav';
const METODOS =
  'OPTIONS, PROPFIND, PROPPATCH, GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, LOCK, UNLOCK';
/** Os pedidos reais têm menos de 4 KB, e a leitura fica lenta com XML grande feito de má-fé. */
const CORPO_XML_MAXIMO = 16 * 1024;
const NS_WINDOWS = 'urn:schemas-microsoft-com:';

/** O que um caminho de /dav aponta. `nomes` é o caminho dentro do espaço. */
interface Alvo {
  espaco: Espaco | null;
  nomes: string[];
  no: No | null;
  /** Identifica o item nos bloqueios, sem diferença de maiúsculas. */
  chave: string;
}

const ROTULO = { empresa: 'Empresa', pessoal: 'Pessoal' } as const;
const naoEncontrado = () => new ErroApp(404, 'nao_encontrado', 'Não encontrado');
const proibido = (m: string) => new ErroApp(403, 'proibido', m);

/**
 * WebDAV (RFC 4918, classes 1 e 2) com o que o Windows, o macOS e o rclone usam. É uma casca
 * sobre os mesmos serviços da web: excluir vai para a lixeira e sobrescrever cria versão.
 */
@Injectable()
export class WebdavService {
  private readonly log = new Logger(WebdavService.name);
  private readonly bloqueios = new Bloqueios();

  constructor(
    private readonly guard: AcessoGuard,
    private readonly espacos: EspacosService,
    private readonly arvore: ArvoreService,
    private readonly conteudo: ConteudoService,
    private readonly lixeira: LixeiraService,
    private readonly disco: DiscoService,
  ) {}

  readonly middleware = (req: Request, res: Response, _next: NextFunction): void => {
    this.atender(req, res).catch((e: unknown) => {
      const status = e instanceof ErroApp ? e.getStatus() : statusDoDisco(e);
      // Quem desistiu no meio de um envio não é erro do servidor.
      if (status >= 500 && !req.destroyed) this.log.error(e);
      if (res.headersSent) return void res.destroy();
      if (status === 401) {
        res.setHeader('WWW-Authenticate', 'Basic realm="Conceito Cloud", charset="UTF-8"');
      }
      // Sobrou corpo por ler: fecha a conexão em vez de receber gigabytes para jogar fora.
      if (!req.complete) res.setHeader('Connection', 'close');
      res
        .status(status)
        .type('text/plain')
        .send(e instanceof ErroApp ? e.message : 'Erro interno');
    });
  };

  private async atender(req: Request, res: Response): Promise<void> {
    // Só senha de app: aceitar o cookie aqui abriria estas rotas, sem anti-CSRF, a outros sites.
    const acesso = lerBasic(req.headers.authorization)
      ? await this.guard.autenticar(req, res)
      : null;
    if (!acesso) throw new ErroApp(401, 'nao_autenticado', 'Use uma senha de app');
    const u = acesso.usuario;

    switch (req.method) {
      case 'OPTIONS':
        res.set({ DAV: '1, 2', 'MS-Author-Via': 'DAV', Allow: METODOS }).status(200).end();
        return;
      case 'PROPFIND':
        return this.propfind(u, req, res);
      case 'PROPPATCH':
        return this.proppatch(u, req, res);
      case 'GET':
      case 'HEAD':
        return this.baixar(u, req, res);
      case 'PUT':
        return this.gravar(u, req, res);
      case 'MKCOL':
        return this.criarPasta(u, req, res);
      case 'DELETE':
        return this.excluir(u, req, res);
      case 'COPY':
      case 'MOVE':
        return this.copiarOuMover(u, req, res);
      case 'LOCK':
        return this.bloquear(u, req, res);
      case 'UNLOCK':
        return this.desbloquear(u, req, res);
      default:
        res.setHeader('Allow', METODOS);
        throw new ErroApp(405, 'metodo_invalido', 'Método não permitido');
    }
  }

  // ---------- caminhos ----------

  private async alvo(u: Usuario, caminho: string): Promise<Alvo> {
    let partes: string[];
    try {
      partes = caminho
        .split('/')
        .filter(Boolean)
        .map((p) => decodeURIComponent(p).normalize('NFC'));
    } catch {
      throw new ErroApp(400, 'caminho_invalido', 'Endereço inválido');
    }
    if (partes.some((p) => p === '..' || p === '.' || p.includes('/'))) {
      throw new ErroApp(400, 'caminho_invalido', 'Endereço inválido');
    }
    const [raiz, ...nomes] = partes;
    if (raiz === undefined) return { espaco: null, nomes: [], no: null, chave: '' };
    const espaco = (await this.espacos.doUsuario(u)).find(
      (e) => chaveDoNome(ROTULO[e.tipo]) === chaveDoNome(raiz),
    );
    if (!espaco) throw naoEncontrado();
    return {
      espaco,
      nomes,
      no: nomes.length ? await this.arvore.porCaminho(espaco, nomes) : null,
      chave: [espaco.id, ...nomes.map(chaveDoNome)].join('/'),
    };
  }

  private existe = (a: Alvo) => a.no !== null || a.nomes.length === 0;
  private ehPasta = (a: Alvo) => this.existe(a) && a.no?.tipo !== 'arquivo';

  /** Pasta onde o alvo está ou seria criado. 409 se ela não existe, como pede a RFC. */
  private async pastaDe(a: Alvo): Promise<Local> {
    const espacoId = a.espaco!.id;
    if (a.nomes.length === 1) return { espacoId, pastaId: null };
    const pai = await this.arvore.porCaminho(a.espaco!, a.nomes.slice(0, -1));
    if (pai?.tipo !== 'pasta') throw new ErroApp(409, 'sem_pasta', 'A pasta não existe');
    return { espacoId, pastaId: pai.id };
  }

  private exigirItem(a: Alvo): void {
    if (!a.nomes.length) throw proibido('Esta pasta é fixa');
  }

  private exigirSemBloqueio(u: Usuario, req: Request, a: Alvo, comFilhos = false): void {
    const tokens = lerTokens(req.get('If'), req.get('Lock-Token'));
    if (this.bloqueios.impede(a.chave, tokens, u.id, comFilhos)) {
      throw new ErroApp(423, 'bloqueado', 'O arquivo está aberto em outro lugar');
    }
  }

  // ---------- leitura ----------

  private async propfind(u: Usuario, req: Request, res: Response): Promise<void> {
    const profundidade = req.get('Depth')?.toLowerCase() ?? '1';
    // O corpo diz quais propriedades o cliente quer; respondemos sempre todas as que temos.
    await lerXml(req);
    const a = await this.alvo(u, req.path);
    if (!this.existe(a)) throw naoEncontrado();
    if (profundidade === 'infinity') {
      res
        .status(403)
        .type('application/xml')
        .send(`${CABECALHO_XML}<D:error xmlns:D="DAV:"><D:propfind-finite-depth/></D:error>`);
      return;
    }

    const { total, livre } = await this.disco.espaco();
    const cota = { usado: total - livre, livre };
    const base = `${ROTA_DAV}/`;
    const caminho = (partes: string[]) => base + partes.map(encodeURIComponent).join('/');

    res.status(207).type('application/xml; charset=utf-8');
    res.write(`${CABECALHO_XML}<D:multistatus xmlns:D="DAV:">`);
    if (!a.espaco) {
      res.write(pasta(base, 'Conceito Cloud', null, cota));
      if (profundidade !== '0') {
        for (const e of await this.espacos.doUsuario(u)) {
          res.write(pasta(`${caminho([ROTULO[e.tipo]])}/`, ROTULO[e.tipo], null, cota));
        }
      }
    } else {
      const partes = [ROTULO[a.espaco.tipo], ...a.nomes.slice(0, -1)];
      if (a.no) partes.push(a.no.nome);
      const descrever = (no: No, p: string[], chave: string) =>
        no.tipo === 'pasta'
          ? pasta(`${caminho(p)}/`, no.nome, no, cota, this.bloqueios.sobre(chave))
          : arquivo(caminho(p), no, this.bloqueios.sobre(chave));
      res.write(
        a.no
          ? descrever(a.no, partes, a.chave)
          : pasta(`${caminho(partes)}/`, partes.at(-1)!, null, cota),
      );
      if (profundidade !== '0' && this.ehPasta(a)) {
        for (const f of await this.arvore.filhos(a.espaco.id, a.no?.id ?? null)) {
          const pedaco = descrever(f, [...partes, f.nome], `${a.chave}/${f.nomeChave}`);
          if (!res.write(pedaco)) await drenar(res);
        }
      }
    }
    res.end('</D:multistatus>');
  }

  private async baixar(u: Usuario, req: Request, res: Response): Promise<void> {
    const a = await this.alvo(u, req.path);
    if (!this.existe(a)) throw naoEncontrado();
    if (a.no?.tipo !== 'arquivo') {
      throw new ErroApp(405, 'e_pasta', 'Abra este endereço como unidade de rede');
    }
    const absoluto = await this.arvore.absolutoDoNo(a.no);
    await this.disco.conferirSemLinks(absoluto);
    const { nome, etag, mtime, tamanho } = a.no;
    await enviarArquivo(res, { absoluto, nome, etag, mtime, tamanho });
  }

  // ---------- escrita ----------

  private async gravar(u: Usuario, req: Request, res: Response): Promise<void> {
    if (req.get('Content-Range')) {
      throw new ErroApp(400, 'parcial', 'Envio parcial não é aceito');
    }
    const a = await this.alvo(u, req.path);
    this.exigirItem(a);
    if (a.no?.tipo === 'pasta') throw new ErroApp(405, 'e_pasta', 'Já existe uma pasta aqui');
    this.exigirSemBloqueio(u, req, a);
    const local = await this.pastaDe(a);
    const declarado = Number(req.get('Content-Length') ?? req.get('X-Expected-Entity-Length') ?? 0);
    if (declarado + FOLGA > (await this.disco.espaco()).livre) throw semEspaco();

    const mtime = Number(req.get('X-OC-Mtime'));
    const temData = Number.isFinite(mtime) && mtime > 0 && mtime < 8.64e12;
    const recebido = await this.disco.receber(req);
    const { no, criado } = await this.conteudo.gravar(u, local, a.nomes.at(-1)!, recebido, {
      esperada: etagEsperada(req),
      mtime: temData ? new Date(mtime * 1000) : undefined,
    });
    if (temData) res.setHeader('X-OC-Mtime', 'accepted');
    res
      .status(criado ? 201 : 204)
      .set({ ETag: `"${no.etag}"`, 'Last-Modified': no.mtime.toUTCString() })
      .end();
  }

  private async criarPasta(u: Usuario, req: Request, res: Response): Promise<void> {
    if (Number(req.get('Content-Length') ?? 0) > 0) {
      throw new ErroApp(415, 'corpo_invalido', 'MKCOL não aceita corpo');
    }
    const a = await this.alvo(u, req.path);
    if (this.existe(a)) throw new ErroApp(405, 'nome_existe', 'Já existe um item aqui');
    this.exigirSemBloqueio(u, req, a);
    await this.arvore.criarPasta(u, await this.pastaDe(a), a.nomes.at(-1)!);
    res.status(201).end();
  }

  private async excluir(u: Usuario, req: Request, res: Response): Promise<void> {
    const a = await this.alvo(u, req.path);
    this.exigirItem(a);
    if (!a.no) throw naoEncontrado();
    this.exigirSemBloqueio(u, req, a, true);
    await this.lixeira.excluir(u, a.no.id);
    this.bloqueios.esquecer(a.chave);
    res.status(204).end();
  }

  private async copiarOuMover(u: Usuario, req: Request, res: Response): Promise<void> {
    const mover = req.method === 'MOVE';
    const de = await this.alvo(u, req.path);
    const para = await this.alvo(u, caminhoDoDestino(req.get('Destination')));
    this.exigirItem(de);
    this.exigirItem(para);
    if (!de.no) throw naoEncontrado();
    if (mover) this.exigirSemBloqueio(u, req, de, true);
    this.exigirSemBloqueio(u, req, para, true);

    const local = await this.pastaDe(para);
    const nome = para.nomes.at(-1)!;
    const mesmoItem = para.no?.id === de.no.id;
    if (mesmoItem && !mover) throw proibido('Origem e destino são iguais');
    const ocupado = para.no && !mesmoItem ? para.no : null;
    if (ocupado && req.get('Overwrite')?.toUpperCase() === 'F') {
      throw new ErroApp(412, 'nome_existe', 'O destino já existe');
    }
    if (`${para.chave}/`.startsWith(`${de.chave}/`) && !mesmoItem) {
      throw proibido('Uma pasta não pode ir para dentro dela mesma');
    }
    if (`${de.chave}/`.startsWith(`${para.chave}/`) && !mesmoItem) {
      throw proibido('O destino contém a origem');
    }

    // O destino substituído vai para a lixeira. Se a operação falhar depois, ele volta.
    const naLixeira = ocupado ? await this.lixeira.excluir(u, ocupado.id) : null;
    try {
      if (mover) {
        await this.arvore.mover(u, de.no.id, { nome, local });
      } else if (de.no.tipo === 'pasta' && req.get('Depth') === '0') {
        await this.arvore.criarPasta(u, local, nome);
      } else {
        await this.arvore.copiar(u, de.no.id, local, nome);
      }
    } catch (e) {
      if (naLixeira) await this.lixeira.restaurar(u, naLixeira);
      throw e;
    }
    if (mover) this.bloqueios.esquecer(de.chave);
    res.status(ocupado || mesmoItem ? 204 : 201).end();
  }

  /**
   * O Windows grava as datas e os atributos por aqui depois de copiar. Guardamos a data de
   * modificação e aceitamos o resto sem guardar: recusar faria o Explorador mostrar erro.
   */
  private async proppatch(u: Usuario, req: Request, res: Response): Promise<void> {
    const a = await this.alvo(u, req.path);
    const props = lerProppatch(await lerXml(req));
    if (!this.existe(a)) throw naoEncontrado();
    this.exigirSemBloqueio(u, req, a);
    const data = props.find((p) => p.ns === NS_WINDOWS && p.nome === 'Win32LastModifiedTime');
    const mtime = data ? new Date(data.valor) : null;
    if (a.no?.tipo === 'arquivo' && mtime && !Number.isNaN(mtime.getTime())) {
      await this.conteudo.definirData(u, a.no.id, mtime);
    }
    const bloco = (aceita: boolean, status: string) => {
      const lista = props.filter((p) => (p.ns === NS_WINDOWS) === aceita);
      if (!lista.length) return '';
      const nomes = lista.map((p) => `<${p.nome} xmlns="${esc(p.ns)}"/>`).join('');
      return `<D:propstat><D:prop>${nomes}</D:prop><D:status>HTTP/1.1 ${status}</D:status></D:propstat>`;
    };
    res
      .status(207)
      .type('application/xml; charset=utf-8')
      .send(
        `${CABECALHO_XML}<D:multistatus xmlns:D="DAV:"><D:response><D:href>${esc(
          ROTA_DAV + req.path,
        )}</D:href>${bloco(true, '200 OK')}${bloco(false, '403 Forbidden')}</D:response></D:multistatus>`,
      );
  }

  // ---------- bloqueios ----------

  private async bloquear(u: Usuario, req: Request, res: Response): Promise<void> {
    const a = await this.alvo(u, req.path);
    const corpo = await lerXml(req);
    const prazo = lerPrazo(req.get('Timeout'));
    const responder = (b: Bloqueio, status: number) => {
      res
        .status(status)
        .set('Lock-Token', `<${b.token}>`)
        .type('application/xml; charset=utf-8')
        .send(
          `${CABECALHO_XML}<D:prop xmlns:D="DAV:"><D:lockdiscovery>${descreverBloqueio(b)}</D:lockdiscovery></D:prop>`,
        );
    };
    if (!corpo.trim()) {
      const b = this.bloqueios.renovar(lerTokens(req.get('If')), u.id, prazo);
      if (!b) throw new ErroApp(412, 'sem_bloqueio', 'O bloqueio não existe mais');
      return responder(b, 200);
    }
    this.exigirItem(a);
    // Um arquivo que ainda não existe pode ser bloqueado; ele só aparece quando for gravado.
    if (!a.no) await this.pastaDe(a);
    const infinito = req.get('Depth') !== '0';
    if (this.bloqueios.sobre(a.chave, infinito).length) {
      throw new ErroApp(423, 'bloqueado', 'O arquivo está aberto em outro lugar');
    }
    const dono = /<(?:[\w.-]+:)?owner[^>]*>([\s\S]*?)<\/(?:[\w.-]+:)?owner>/.exec(corpo)?.[1] ?? '';
    const b = this.bloqueios.criar(
      {
        caminho: a.chave,
        dono:
          dono
            .replace(/<[^>]*>/g, '')
            .trim()
            .slice(0, 200) || u.nome,
        usuarioId: u.id,
        infinito,
      },
      prazo,
    );
    responder(b, a.no ? 200 : 201);
  }

  private async desbloquear(u: Usuario, req: Request, res: Response): Promise<void> {
    const [token] = lerTokens(req.get('Lock-Token'));
    if (!token) throw new ErroApp(400, 'sem_token', 'Falta o cabeçalho Lock-Token');
    if (!this.bloqueios.soltar(token, u.id)) {
      throw new ErroApp(409, 'sem_bloqueio', 'O bloqueio não existe mais');
    }
    res.status(204).end();
  }
}

// ---------- apoio ----------

function etagEsperada(req: Request): EtagEsperada {
  if (req.get('If-None-Match') === '*') return null;
  return /^(?:W\/)?"([^"]+)"$/.exec(req.get('If-Match') ?? '')?.[1];
}

/** Aceita o endereço completo ou só o caminho; o servidor do endereço é ignorado. */
function caminhoDoDestino(cabecalho?: string): string {
  if (!cabecalho) throw new ErroApp(400, 'sem_destino', 'Falta o cabeçalho Destination');
  let caminho: string;
  try {
    caminho = new URL(cabecalho, 'http://interno').pathname;
  } catch {
    throw new ErroApp(400, 'caminho_invalido', 'Destino inválido');
  }
  if (!caminho.startsWith(`${ROTA_DAV}/`)) {
    throw new ErroApp(502, 'caminho_invalido', 'O destino fica fora desta nuvem');
  }
  return caminho.slice(ROTA_DAV.length);
}

async function lerXml(req: Request): Promise<string> {
  if (Number(req.get('Content-Length') ?? 0) > CORPO_XML_MAXIMO) {
    throw new ErroApp(413, 'grande_demais', 'Pedido grande demais');
  }
  let tamanho = 0;
  req.on('data', (p: Buffer) => {
    tamanho += p.length;
    if (tamanho > CORPO_XML_MAXIMO) req.destroy();
  });
  return text(req);
}

const drenar = (res: Response) =>
  new Promise<void>((ok) => {
    const fim = () => {
      res.off('drain', fim);
      res.off('close', fim);
      ok();
    };
    res.once('drain', fim);
    res.once('close', fim);
  });

function statusDoDisco(e: unknown): number {
  const codigo = (e as NodeJS.ErrnoException | null)?.code;
  return codigo === 'ENOSPC' ? 507 : codigo === 'ENAMETOOLONG' ? 400 : 500;
}

const descreverBloqueio = (b: Bloqueio) =>
  '<D:activelock><D:locktype><D:write/></D:locktype><D:lockscope><D:exclusive/></D:lockscope>' +
  `<D:depth>${b.infinito ? 'infinity' : '0'}</D:depth><D:owner>${esc(b.dono)}</D:owner>` +
  `<D:timeout>Second-${Math.max(1, Math.round((b.expira - Date.now()) / 1000))}</D:timeout>` +
  `<D:locktoken><D:href>${esc(b.token)}</D:href></D:locktoken></D:activelock>`;

const resposta = (href: string, props: string) =>
  `<D:response><D:href>${esc(href)}</D:href><D:propstat><D:prop>${props}</D:prop>` +
  '<D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>';

const comuns = (nome: string, mtime: Date | undefined, bloqueios: Bloqueio[]) =>
  `<D:displayname>${esc(nome)}</D:displayname>` +
  (mtime
    ? `<D:getlastmodified>${mtime.toUTCString()}</D:getlastmodified><D:creationdate>${mtime.toISOString()}</D:creationdate>`
    : '') +
  '<D:supportedlock><D:lockentry><D:lockscope><D:exclusive/></D:lockscope>' +
  '<D:locktype><D:write/></D:locktype></D:lockentry></D:supportedlock>' +
  `<D:lockdiscovery>${bloqueios.map(descreverBloqueio).join('')}</D:lockdiscovery>`;

const pasta = (
  href: string,
  nome: string,
  no: No | null,
  cota: { usado: number; livre: number },
  bloqueios: Bloqueio[] = [],
) =>
  resposta(
    href,
    '<D:resourcetype><D:collection/></D:resourcetype>' +
      comuns(nome, no?.mtime, bloqueios) +
      (no ? `<D:getetag>"${esc(no.etag)}"</D:getetag>` : '') +
      `<D:quota-available-bytes>${cota.livre}</D:quota-available-bytes>` +
      `<D:quota-used-bytes>${cota.usado}</D:quota-used-bytes>`,
  );

const arquivo = (href: string, no: No, bloqueios: Bloqueio[]) =>
  resposta(
    href,
    '<D:resourcetype/>' +
      comuns(no.nome, no.mtime, bloqueios) +
      `<D:getcontentlength>${no.tamanho}</D:getcontentlength>` +
      `<D:getcontenttype>${tipoSeguro(no.nome) ?? 'application/octet-stream'}</D:getcontenttype>` +
      `<D:getetag>"${esc(no.etag)}"</D:getetag>`,
  );
