import { createHmac, randomBytes, timingSafeEqual } from 'node:crypto';
import { Inject, Injectable } from '@nestjs/common';
import argon2 from 'argon2';
import { DataSource, IsNull, MoreThan } from 'typeorm';
import { LimiteService } from '../acesso/limite.service.js';
import { sha256 } from '../acesso/sessoes.service.js';
import { ArvoreService } from '../arquivos/arvore.service.js';
import { AcessoLink, LinkTemporario, No, Usuario } from '../banco/entidades.js';
import { ErroApp } from '../comum/erros.js';
import type { Ambiente } from '../config/ambiente.js';
import { AMBIENTE } from '../config/configuracao.module.js';

const ATIVO = `l.revogado_em IS NULL AND l.expira_em > now()
  AND EXISTS (SELECT 1 FROM nodes n WHERE n.id = l.node_id AND n.excluido_em IS NULL)
  AND EXISTS (SELECT 1 FROM users u WHERE u.id = l.criado_por AND u.ativo)`;

@Injectable()
export class LinksService {
  constructor(
    private readonly banco: DataSource,
    private readonly arvore: ArvoreService,
    private readonly limite: LimiteService,
    @Inject(AMBIENTE) private readonly env: Ambiente,
  ) {}

  /** O endereço só existe nesta resposta: o banco guarda apenas o hash do token. */
  async criar(
    usuario: Usuario,
    nodeId: string,
    horas: number,
    senha?: string,
  ): Promise<{ link: LinkTemporario; no: No; url: string }> {
    if (horas > this.env.LINK_MAX_DIAS * 24) {
      throw new ErroApp(
        400,
        'prazo_longo',
        `Um link dura no máximo ${this.env.LINK_MAX_DIAS} dias`,
      );
    }
    const no = await this.arvore.obter(usuario, nodeId);
    const token = randomBytes(16).toString('base64url');
    const repo = this.banco.getRepository(LinkTemporario);
    const link = await repo.save(
      repo.create({
        tokenHash: sha256(token),
        nodeId,
        criadoPor: usuario.id,
        expiraEm: new Date(Date.now() + horas * 3_600_000),
        senhaHash: senha ? await argon2.hash(senha) : null,
      }),
    );
    return { link, no, url: `${this.env.LINKS_URL ?? ''}/s/${token}` };
  }

  async listar(usuario: Usuario): Promise<{ link: LinkTemporario; nome: string }[]> {
    const links = await this.banco.getRepository(LinkTemporario).find({
      where: { criadoPor: usuario.id, revogadoEm: IsNull(), expiraEm: MoreThan(new Date()) },
      order: { criadoEm: 'DESC' },
    });
    const nos = this.banco.getRepository(No);
    return Promise.all(
      links.map(async (link) => ({
        link,
        nome: (await nos.findOneByOrFail({ id: link.nodeId })).nome,
      })),
    );
  }

  async revogar(usuario: Usuario, id: string): Promise<void> {
    const r = await this.banco
      .getRepository(LinkTemporario)
      .update({ id, criadoPor: usuario.id, revogadoEm: IsNull() }, { revogadoEm: new Date() });
    if (!r.affected) throw new ErroApp(404, 'nao_encontrado', 'Não encontrado');
  }

  /** Há algum link valendo? É só isto que o `funil` fica sabendo. */
  async haAtivos(): Promise<boolean> {
    const [{ ha }] = await this.banco.query(
      `SELECT EXISTS (SELECT 1 FROM share_links l WHERE ${ATIVO}) AS ha`,
    );
    return ha;
  }

  /** 410 se venceu; 404 para todo o resto (revogado, excluído ou inventado). */
  async abrir(token: string): Promise<{ link: LinkTemporario; no: No }> {
    const repo = this.banco.getRepository(LinkTemporario);
    const link = await repo.findOneBy({ tokenHash: sha256(token), revogadoEm: IsNull() });
    if (!link) throw new ErroApp(404, 'nao_encontrado', 'Este link não existe');
    if (link.expiraEm <= new Date()) throw new ErroApp(410, 'expirado', 'Este link venceu');
    const no = await this.banco
      .getRepository(No)
      .findOneBy({ id: link.nodeId, excluidoEm: IsNull() });
    const criador = await this.banco
      .getRepository(Usuario)
      .existsBy({ id: link.criadoPor, ativo: true });
    if (!no || !criador) throw new ErroApp(404, 'nao_encontrado', 'Este link não existe');
    return { link, no };
  }

  /** Prova de que a senha foi digitada, sem guardar nada: só quem tem o hash consegue gerar. */
  passe(link: LinkTemporario): string {
    return createHmac('sha256', link.senhaHash!).update(link.id).digest('base64url');
  }

  passou(link: LinkTemporario, passe: unknown): boolean {
    if (!link.senhaHash) return true;
    if (typeof passe !== 'string') return false;
    const certo = Buffer.from(this.passe(link));
    const dado = Buffer.from(passe);
    return certo.length === dado.length && timingSafeEqual(certo, dado);
  }

  async conferirSenha(link: LinkTemporario, senha: string, ip: string): Promise<boolean> {
    if (!link.senhaHash) return true;
    const hash = link.senhaHash;
    // Quem tem o link e não a senha não pode bloquear quem tem as duas coisas.
    const chaves = [`link:${link.id}:${ip}`, { chave: `link:${link.id}`, max: 50 }];
    const certo = await this.limite.tentar(chaves, async () =>
      (await argon2.verify(hash, senha)) ? true : null,
    );
    return certo === true;
  }

  async registrarDownload(link: LinkTemporario, ip?: string, userAgent?: string): Promise<void> {
    await this.banco
      .getRepository(AcessoLink)
      .insert({ linkId: link.id, ip: ip ?? null, userAgent: userAgent?.slice(0, 300) ?? null });
    await this.banco.getRepository(LinkTemporario).increment({ id: link.id }, 'downloads', 1);
  }
}
