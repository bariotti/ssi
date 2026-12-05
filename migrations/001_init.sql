-- Migração inicial do sistema de SSI. Esta é a mesma DDL executada por
-- internal/db/db.go na 1ª execução (CREATE TABLE IF NOT EXISTS). Mantida aqui
-- como documentação/fonte SDD do schema.

CREATE TABLE IF NOT EXISTS ssi (
  id                 INTEGER PRIMARY KEY AUTOINCREMENT,
  bic                TEXT NOT NULL,
  moeda              TEXT NOT NULL,
  produtos           TEXT NOT NULL DEFAULT 'ANYY',
  status             TEXT NOT NULL DEFAULT 'ativa',
  banqueiro_tipo     TEXT NOT NULL DEFAULT '',
  banqueiro_bic      TEXT NOT NULL DEFAULT '',
  banqueiro_nome     TEXT NOT NULL DEFAULT '',
  banqueiro_esquema  TEXT NOT NULL DEFAULT '',
  banqueiro_codigo   TEXT NOT NULL DEFAULT '',
  banqueiro_conta    TEXT NOT NULL DEFAULT '',
  beneficiario_tipo     TEXT NOT NULL DEFAULT '',
  beneficiario_bic      TEXT NOT NULL DEFAULT '',
  beneficiario_nome     TEXT NOT NULL DEFAULT '',
  beneficiario_esquema  TEXT NOT NULL DEFAULT '',
  beneficiario_codigo   TEXT NOT NULL DEFAULT '',
  beneficiario_conta    TEXT NOT NULL DEFAULT '',
  instrucoes         TEXT NOT NULL DEFAULT '',
  vigente_de         TEXT NOT NULL DEFAULT '',
  vigente_ate        TEXT NOT NULL DEFAULT '',
  origem             TEXT NOT NULL DEFAULT 'MANUAL',
  ref_mensagem       TEXT NOT NULL DEFAULT '',
  criado_em          TEXT NOT NULL,
  criado_por         TEXT NOT NULL DEFAULT '',
  atualizado_em      TEXT NOT NULL,
  atualizado_por     TEXT NOT NULL DEFAULT ''
);
-- Chave natural (RN-001).
-- Chave natural: BIC + moeda + conjunto canônico de produtos (:22F:).
CREATE UNIQUE INDEX IF NOT EXISTS ux_ssi_chave_prod ON ssi(bic, moeda, produtos);

CREATE TABLE IF NOT EXISTS ssi_intermediario (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  ssi_id  INTEGER NOT NULL REFERENCES ssi(id) ON DELETE CASCADE,
  ordem   INTEGER NOT NULL,
  tipo    TEXT NOT NULL DEFAULT '',
  bic     TEXT NOT NULL DEFAULT '',
  nome    TEXT NOT NULL DEFAULT '',
  esquema TEXT NOT NULL DEFAULT '',
  codigo  TEXT NOT NULL DEFAULT '',
  conta   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ix_interm_ssi ON ssi_intermediario(ssi_id, ordem);

CREATE TABLE IF NOT EXISTS ssi_versao (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  ssi_id       INTEGER NOT NULL,
  versao       INTEGER NOT NULL,
  snapshot     TEXT NOT NULL,
  origem       TEXT NOT NULL DEFAULT '',
  ref_mensagem TEXT NOT NULL DEFAULT '',
  criado_em    TEXT NOT NULL,
  criado_por   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ix_versao_ssi ON ssi_versao(ssi_id, versao);

CREATE TABLE IF NOT EXISTS solicitacao (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  operacao    TEXT NOT NULL,
  ssi_id      INTEGER,
  payload     TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'pendente',
  maker       TEXT NOT NULL DEFAULT '',
  checker     TEXT NOT NULL DEFAULT '',
  motivo      TEXT NOT NULL DEFAULT '',
  criado_em   TEXT NOT NULL,
  decidido_em TEXT
);
CREATE INDEX IF NOT EXISTS ix_solic_status ON solicitacao(status);

CREATE TABLE IF NOT EXISTS auditoria (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  em      TEXT NOT NULL,
  ator    TEXT NOT NULL DEFAULT '',
  acao    TEXT NOT NULL,
  ssi_id  INTEGER,
  detalhe TEXT NOT NULL DEFAULT '',
  dados   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ix_audit_em ON auditoria(em);

CREATE TABLE IF NOT EXISTS mensagem_bruta (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  recebida_em  TEXT NOT NULL,
  ref_mensagem TEXT NOT NULL DEFAULT '',
  conteudo     TEXT NOT NULL,
  origem       TEXT NOT NULL DEFAULT 'MT671'
);
