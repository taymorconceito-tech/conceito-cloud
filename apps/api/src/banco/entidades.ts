import { Column, Entity, PrimaryColumn, PrimaryGeneratedColumn } from 'typeorm';

/** bigint chega do PostgreSQL como texto; tamanhos de arquivo cabem com folga em number. */
const numero = {
  to: (v: number) => v,
  from: (v: string | null) => (v === null ? null : Number(v)),
};

export type Papel = 'admin' | 'membro';
export type TipoNo = 'arquivo' | 'pasta';
export type TipoMudanca = 'create' | 'update' | 'move' | 'delete' | 'restore';

@Entity('users')
export class Usuario {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('text') email: string;
  @Column('text') nome: string;
  @Column('text', { default: 'membro' }) papel: Papel;
  @Column('text', { name: 'firebase_uid', nullable: true }) firebaseUid: string | null;
  @Column('boolean', { default: true }) ativo: boolean;
  @Column('timestamptz', { name: 'criado_em', default: () => 'now()' }) criadoEm: Date;
}

@Entity('sessions')
export class Sessao {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('text', { name: 'token_hash' }) tokenHash: string;
  @Column('uuid', { name: 'user_id' }) userId: string;
  @Column('timestamptz', { name: 'criado_em', default: () => 'now()' }) criadoEm: Date;
  @Column('timestamptz', { name: 'expira_em' }) expiraEm: Date;
  @Column('timestamptz', { name: 'ultimo_uso', default: () => 'now()' }) ultimoUso: Date;
  @Column('text', { name: 'user_agent', nullable: true }) userAgent: string | null;
  @Column('text', { nullable: true }) ip: string | null;
}

@Entity('app_passwords')
export class SenhaApp {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('uuid', { name: 'user_id' }) userId: string;
  @Column('text') nome: string;
  @Column('text') hash: string;
  @Column('timestamptz', { name: 'criado_em', default: () => 'now()' }) criadoEm: Date;
  @Column('timestamptz', { name: 'ultimo_uso', nullable: true }) ultimoUso: Date | null;
  @Column('timestamptz', { name: 'revogada_em', nullable: true }) revogadaEm: Date | null;
}

@Entity('spaces')
export class Espaco {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('text') tipo: 'empresa' | 'pessoal';
  @Column('uuid', { name: 'dono_id', nullable: true }) donoId: string | null;
  /** Relativa a DATA_DIR/arquivos. */
  @Column('text') raiz: string;
}

@Entity('nodes')
export class No {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('uuid', { name: 'space_id' }) spaceId: string;
  /** Nulo quando o item está na raiz do espaço. */
  @Column('uuid', { name: 'parent_id', nullable: true }) parentId: string | null;
  @Column('text') nome: string;
  /** Nome sem diferença de maiúsculas, para a unicidade (o Windows não diferencia). */
  @Column('text', { name: 'nome_chave' }) nomeChave: string;
  @Column('text') tipo: TipoNo;
  @Column('bigint', { default: 0, transformer: numero }) tamanho: number;
  @Column('text', { nullable: true }) sha256: string | null;
  @Column('text') etag: string;
  @Column('timestamptz', { default: () => 'now()' }) mtime: Date;
  @Column('uuid', { name: 'criado_por', nullable: true }) criadoPor: string | null;
  @Column('timestamptz', { name: 'atualizado_em', default: () => 'now()' }) atualizadoEm: Date;
  @Column('timestamptz', { name: 'excluido_em', nullable: true }) excluidoEm: Date | null;
}

@Entity('versions')
export class Versao {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('uuid', { name: 'node_id' }) nodeId: string;
  @Column('integer') n: number;
  @Column('bigint', { transformer: numero }) tamanho: number;
  @Column('text') sha256: string;
  @Column('timestamptz') mtime: Date;
  /** Relativo a DATA_DIR. */
  @Column('text') caminho: string;
  @Column('uuid', { name: 'criado_por', nullable: true }) criadoPor: string | null;
  @Column('timestamptz', { name: 'criado_em', default: () => 'now()' }) criadoEm: Date;
}

@Entity('trash')
export class ItemLixeira {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('uuid', { name: 'node_id' }) nodeId: string;
  @Column('uuid', { name: 'space_id' }) spaceId: string;
  @Column('text', { name: 'caminho_original' }) caminhoOriginal: string;
  /** Relativo a DATA_DIR. */
  @Column('text') caminho: string;
  @Column('uuid', { name: 'excluido_por', nullable: true }) excluidoPor: string | null;
  @Column('timestamptz', { name: 'excluido_em', default: () => 'now()' }) excluidoEm: Date;
}

@Entity('changes')
export class Mudanca {
  @PrimaryGeneratedColumn('identity', { type: 'bigint', generatedIdentity: 'ALWAYS' }) seq: string;
  @Column('uuid', { name: 'space_id' }) spaceId: string;
  @Column('uuid', { name: 'node_id' }) nodeId: string;
  @Column('text') tipo: TipoMudanca;
  @Column('text') caminho: string;
  @Column('text', { nullable: true }) etag: string | null;
  @Column('timestamptz', { default: () => 'now()' }) quando: Date;
}

@Entity('share_links')
export class LinkTemporario {
  @PrimaryGeneratedColumn('uuid') id: string;
  @Column('text', { name: 'token_hash' }) tokenHash: string;
  @Column('uuid', { name: 'node_id' }) nodeId: string;
  @Column('uuid', { name: 'criado_por' }) criadoPor: string;
  @Column('timestamptz', { name: 'criado_em', default: () => 'now()' }) criadoEm: Date;
  @Column('timestamptz', { name: 'expira_em' }) expiraEm: Date;
  @Column('text', { name: 'senha_hash', nullable: true }) senhaHash: string | null;
  @Column('timestamptz', { name: 'revogado_em', nullable: true }) revogadoEm: Date | null;
  @Column('integer', { default: 0 }) downloads: number;
}

@Entity('share_access_log')
export class AcessoLink {
  @PrimaryGeneratedColumn('identity', { type: 'bigint', generatedIdentity: 'ALWAYS' }) id: string;
  @Column('uuid', { name: 'link_id' }) linkId: string;
  @Column('timestamptz', { default: () => 'now()' }) quando: Date;
  @Column('text', { nullable: true }) ip: string | null;
  @Column('text', { name: 'user_agent', nullable: true }) userAgent: string | null;
}

@Entity('login_attempts')
export class TentativaLogin {
  @PrimaryColumn('text') chave: string;
  @Column('integer', { default: 0 }) falhas: number;
  @Column('timestamptz', { name: 'ultima_falha', default: () => 'now()' }) ultimaFalha: Date;
  @Column('timestamptz', { name: 'bloqueado_ate', nullable: true }) bloqueadoAte: Date | null;
}

export const entidades = [
  Usuario,
  Sessao,
  SenhaApp,
  Espaco,
  No,
  Versao,
  ItemLixeira,
  Mudanca,
  LinkTemporario,
  AcessoLink,
  TentativaLogin,
];
