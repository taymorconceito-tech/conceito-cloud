import type { MigrationInterface, QueryRunner } from 'typeorm';

export class EsquemaInicial1765500000000 implements MigrationInterface {
  name = 'EsquemaInicial1765500000000';

  async up(q: QueryRunner): Promise<void> {
    await q.query(`
      CREATE TABLE users (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        email text NOT NULL UNIQUE CHECK (email = lower(email)),
        nome text NOT NULL,
        papel text NOT NULL DEFAULT 'membro' CHECK (papel IN ('admin', 'membro')),
        firebase_uid text UNIQUE,
        ativo boolean NOT NULL DEFAULT true,
        criado_em timestamptz NOT NULL DEFAULT now()
      );

      CREATE TABLE sessions (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        token_hash text NOT NULL UNIQUE,
        user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        criado_em timestamptz NOT NULL DEFAULT now(),
        expira_em timestamptz NOT NULL,
        ultimo_uso timestamptz NOT NULL DEFAULT now(),
        user_agent text,
        ip text
      );
      CREATE INDEX sessions_user ON sessions (user_id);

      CREATE TABLE app_passwords (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        nome text NOT NULL,
        hash text NOT NULL,
        criado_em timestamptz NOT NULL DEFAULT now(),
        ultimo_uso timestamptz,
        revogada_em timestamptz
      );
      CREATE INDEX app_passwords_user ON app_passwords (user_id);

      CREATE TABLE spaces (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        tipo text NOT NULL CHECK (tipo IN ('empresa', 'pessoal')),
        dono_id uuid UNIQUE REFERENCES users(id) ON DELETE RESTRICT,
        raiz text NOT NULL UNIQUE,
        CHECK ((tipo = 'pessoal') = (dono_id IS NOT NULL))
      );
      CREATE UNIQUE INDEX spaces_uma_empresa ON spaces (tipo) WHERE tipo = 'empresa';

      CREATE TABLE nodes (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
        parent_id uuid REFERENCES nodes(id) ON DELETE CASCADE,
        nome text NOT NULL,
        nome_chave text NOT NULL,
        tipo text NOT NULL CHECK (tipo IN ('arquivo', 'pasta')),
        tamanho bigint NOT NULL DEFAULT 0,
        sha256 text,
        etag text NOT NULL,
        mtime timestamptz NOT NULL DEFAULT now(),
        criado_por uuid REFERENCES users(id) ON DELETE SET NULL,
        atualizado_em timestamptz NOT NULL DEFAULT now(),
        excluido_em timestamptz,
        CHECK (tipo = 'pasta' OR sha256 IS NOT NULL)
      );
      CREATE UNIQUE INDEX nodes_nome_unico ON nodes (space_id, parent_id, nome_chave)
        NULLS NOT DISTINCT WHERE excluido_em IS NULL;
      CREATE INDEX nodes_parent ON nodes (parent_id);

      CREATE TABLE versions (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        node_id uuid NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
        n integer NOT NULL,
        tamanho bigint NOT NULL,
        sha256 text NOT NULL,
        mtime timestamptz NOT NULL,
        caminho text NOT NULL UNIQUE,
        criado_por uuid REFERENCES users(id) ON DELETE SET NULL,
        criado_em timestamptz NOT NULL DEFAULT now(),
        UNIQUE (node_id, n)
      );

      CREATE TABLE trash (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        node_id uuid NOT NULL UNIQUE REFERENCES nodes(id) ON DELETE CASCADE,
        space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
        caminho_original text NOT NULL,
        caminho text NOT NULL UNIQUE,
        excluido_por uuid REFERENCES users(id) ON DELETE SET NULL,
        excluido_em timestamptz NOT NULL DEFAULT now()
      );
      CREATE INDEX trash_space ON trash (space_id, excluido_em);

      CREATE TABLE changes (
        seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
        node_id uuid NOT NULL,
        tipo text NOT NULL CHECK (tipo IN ('create', 'update', 'move', 'delete', 'restore')),
        caminho text NOT NULL,
        etag text,
        quando timestamptz NOT NULL DEFAULT now()
      );
      CREATE INDEX changes_space ON changes (space_id, seq);

      CREATE TABLE share_links (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        token_hash text NOT NULL UNIQUE,
        node_id uuid NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
        criado_por uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        criado_em timestamptz NOT NULL DEFAULT now(),
        expira_em timestamptz NOT NULL,
        senha_hash text,
        revogado_em timestamptz,
        downloads integer NOT NULL DEFAULT 0
      );
      CREATE INDEX share_links_node ON share_links (node_id);

      CREATE TABLE share_access_log (
        id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        link_id uuid NOT NULL REFERENCES share_links(id) ON DELETE CASCADE,
        quando timestamptz NOT NULL DEFAULT now(),
        ip text,
        user_agent text
      );
      CREATE INDEX share_access_log_link ON share_access_log (link_id);

      CREATE TABLE login_attempts (
        chave text PRIMARY KEY,
        falhas integer NOT NULL DEFAULT 0,
        ultima_falha timestamptz NOT NULL DEFAULT now(),
        bloqueado_ate timestamptz
      );
    `);
  }

  async down(q: QueryRunner): Promise<void> {
    await q.query(`
      DROP TABLE login_attempts, share_access_log, share_links, changes, trash, versions,
        nodes, spaces, app_passwords, sessions, users
    `);
  }
}
