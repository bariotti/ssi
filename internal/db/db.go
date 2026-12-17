// Package db abre o SQLite e garante o schema. Driver pure-Go (modernc), sem cgo.
package db

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// schema é a DDL idempotente aplicada na abertura (espelha migrations/001_init.sql).
const schema = `
CREATE TABLE IF NOT EXISTS ssi (
  id                 INTEGER PRIMARY KEY AUTOINCREMENT,
  bic                TEXT NOT NULL,
  moeda              TEXT NOT NULL,
  produtos           TEXT NOT NULL DEFAULT 'ANYY',
  preferencia        TEXT NOT NULL DEFAULT 'PREF',
  eq3                TEXT NOT NULL DEFAULT '',
  status             TEXT NOT NULL DEFAULT 'ativa',
  tipo               TEXT NOT NULL DEFAULT 'VOSTRO',
  mensagem_bruta_id  INTEGER,
  banqueiro_tipo     TEXT NOT NULL DEFAULT '',
  banqueiro_bic      TEXT NOT NULL DEFAULT '',
  banqueiro_nome     TEXT NOT NULL DEFAULT '',
  banqueiro_esquema  TEXT NOT NULL DEFAULT '',
  banqueiro_codigo   TEXT NOT NULL DEFAULT '',
  banqueiro_conta    TEXT NOT NULL DEFAULT '',
  banqueiro_contato  TEXT NOT NULL DEFAULT '',
  beneficiario_tipo     TEXT NOT NULL DEFAULT '',
  beneficiario_bic      TEXT NOT NULL DEFAULT '',
  beneficiario_nome     TEXT NOT NULL DEFAULT '',
  beneficiario_esquema  TEXT NOT NULL DEFAULT '',
  beneficiario_codigo   TEXT NOT NULL DEFAULT '',
  beneficiario_conta    TEXT NOT NULL DEFAULT '',
  beneficiario_contato  TEXT NOT NULL DEFAULT '',
  instrucoes         TEXT NOT NULL DEFAULT '',
  vigente_de         TEXT NOT NULL DEFAULT '',
  vigente_ate        TEXT NOT NULL DEFAULT '',
  origem             TEXT NOT NULL DEFAULT 'MANUAL',
  ref_mensagem       TEXT NOT NULL DEFAULT '',
  criado_em          TEXT NOT NULL,
  criado_por         TEXT NOT NULL DEFAULT '',
  atualizado_em      TEXT NOT NULL,
  atualizado_por     TEXT NOT NULL DEFAULT '',
  mt670_pendente     INTEGER NOT NULL DEFAULT 0,
  mt670_em           TEXT NOT NULL DEFAULT ''
);
-- índice único (bic,moeda,produtos) é criado em migrarColunas, após garantir a coluna produtos.

CREATE TABLE IF NOT EXISTS ssi_intermediario (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  ssi_id  INTEGER NOT NULL REFERENCES ssi(id) ON DELETE CASCADE,
  ordem   INTEGER NOT NULL,
  tipo    TEXT NOT NULL DEFAULT '',
  bic     TEXT NOT NULL DEFAULT '',
  nome    TEXT NOT NULL DEFAULT '',
  esquema TEXT NOT NULL DEFAULT '',
  codigo  TEXT NOT NULL DEFAULT '',
  conta   TEXT NOT NULL DEFAULT '',
  contato TEXT NOT NULL DEFAULT ''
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
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  em        TEXT NOT NULL,
  ator      TEXT NOT NULL DEFAULT '',
  acao      TEXT NOT NULL,
  ssi_id    INTEGER,
  detalhe   TEXT NOT NULL DEFAULT '',
  dados     TEXT NOT NULL DEFAULT '',
  prev_hash TEXT NOT NULL DEFAULT '',
  hash      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ix_audit_em ON auditoria(em);

CREATE TABLE IF NOT EXISTS mensagem_bruta (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  recebida_em  TEXT NOT NULL,
  ref_mensagem TEXT NOT NULL DEFAULT '',
  conteudo     TEXT NOT NULL,
  origem       TEXT NOT NULL DEFAULT 'MT671'
);

CREATE TABLE IF NOT EXISTS bic_bloqueado (
  bic        TEXT PRIMARY KEY,
  motivo     TEXT NOT NULL DEFAULT '',
  criado_em  TEXT NOT NULL,
  criado_por TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS alerta (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  em       TEXT NOT NULL,
  tipo     TEXT NOT NULL,
  mensagem TEXT NOT NULL,
  ssi_ref  TEXT NOT NULL DEFAULT '',
  lido     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS ix_alerta_lido ON alerta(lido, id);

CREATE TABLE IF NOT EXISTS usuario (
  login      TEXT PRIMARY KEY,
  nome       TEXT NOT NULL DEFAULT '',
  senha_hash TEXT NOT NULL DEFAULT '',
  salt       TEXT NOT NULL DEFAULT '',
  papeis     TEXT NOT NULL DEFAULT '',
  ativo      INTEGER NOT NULL DEFAULT 1,
  criado_em  TEXT NOT NULL
);

-- Triggers que garantem, no banco, a relação 1:1 entre ID EQ3 e BIC (RN-013):
-- um EQ3 não pode pertencer a dois BICs e um BIC não pode ter dois EQ3 (defesa
-- em profundidade além da validação da aplicação; fecha brecha de concorrência).
CREATE TRIGGER IF NOT EXISTS trg_eq3_ins
BEFORE INSERT ON ssi
WHEN NEW.eq3 <> ''
BEGIN
  SELECT CASE
    WHEN EXISTS (SELECT 1 FROM ssi WHERE eq3=NEW.eq3 AND bic<>NEW.bic)
      THEN RAISE(ABORT,'EQ3 ja pertence a outra contraparte')
    WHEN EXISTS (SELECT 1 FROM ssi WHERE bic=NEW.bic AND eq3<>'' AND eq3<>NEW.eq3)
      THEN RAISE(ABORT,'contraparte ja possui outro EQ3')
  END;
END;
CREATE TRIGGER IF NOT EXISTS trg_eq3_upd
BEFORE UPDATE OF eq3, bic ON ssi
WHEN NEW.eq3 <> ''
BEGIN
  SELECT CASE
    WHEN EXISTS (SELECT 1 FROM ssi WHERE eq3=NEW.eq3 AND bic<>NEW.bic AND id<>NEW.id)
      THEN RAISE(ABORT,'EQ3 ja pertence a outra contraparte')
    WHEN EXISTS (SELECT 1 FROM ssi WHERE bic=NEW.bic AND eq3<>'' AND eq3<>NEW.eq3 AND id<>NEW.id)
      THEN RAISE(ABORT,'contraparte ja possui outro EQ3')
  END;
END;
`

// Abrir abre (ou cria) o banco em caminho e garante o schema.
func Abrir(caminho string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", caminho)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1) // SQLite: serializa escritas, evita "database is locked"
	if _, err := conn.Exec(schema); err != nil {
		conn.Close()
		return nil, fmt.Errorf("aplicar schema: %w", err)
	}
	if err := migrarColunas(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("migrar colunas: %w", err)
	}
	return conn, nil
}

// migrarColunas adiciona, em bancos antigos, as colunas de persona (:95a)
// que o CREATE TABLE IF NOT EXISTS não aplica a tabelas já existentes.
func migrarColunas(conn *sql.DB) error {
	alvo := []struct{ tabela, coluna string }{
		{"ssi", "banqueiro_tipo"}, {"ssi", "banqueiro_esquema"}, {"ssi", "banqueiro_codigo"},
		{"ssi", "beneficiario_tipo"}, {"ssi", "beneficiario_bic"},
		{"ssi", "beneficiario_esquema"}, {"ssi", "beneficiario_codigo"},
		{"ssi_intermediario", "tipo"}, {"ssi_intermediario", "esquema"}, {"ssi_intermediario", "codigo"},
		{"ssi", "banqueiro_contato"}, {"ssi", "beneficiario_contato"}, {"ssi_intermediario", "contato"},
		{"ssi", "eq3"},
		{"auditoria", "prev_hash"}, {"auditoria", "hash"},
	}
	for _, a := range alvo {
		existe, err := colunaExiste(conn, a.tabela, a.coluna)
		if err != nil {
			return err
		}
		if existe {
			continue
		}
		if _, err := conn.Exec("ALTER TABLE " + a.tabela + " ADD COLUMN " + a.coluna + " TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}

	// produto (escalar, legado) -> produtos (lista canônica), trocando o índice único.
	temProdutos, err := colunaExiste(conn, "ssi", "produtos")
	if err != nil {
		return err
	}
	if !temProdutos {
		if _, err := conn.Exec("ALTER TABLE ssi ADD COLUMN produtos TEXT NOT NULL DEFAULT 'ANYY'"); err != nil {
			return err
		}
		if temProduto, err := colunaExiste(conn, "ssi", "produto"); err != nil {
			return err
		} else if temProduto {
			if _, err := conn.Exec("UPDATE ssi SET produtos=produto WHERE produto<>''"); err != nil {
				return err
			}
		}
	}
	if existe, err := colunaExiste(conn, "ssi", "preferencia"); err != nil {
		return err
	} else if !existe {
		if _, err := conn.Exec("ALTER TABLE ssi ADD COLUMN preferencia TEXT NOT NULL DEFAULT 'PREF'"); err != nil {
			return err
		}
	}
	if existe, err := colunaExiste(conn, "ssi", "mensagem_bruta_id"); err != nil {
		return err
	} else if !existe {
		if _, err := conn.Exec("ALTER TABLE ssi ADD COLUMN mensagem_bruta_id INTEGER"); err != nil {
			return err
		}
	}
	// Chave forte = BIC + moeda + produtos + preferência (substitui os índices antigos).
	for _, idx := range []string{"ux_ssi_chave", "ux_ssi_chave_prod"} {
		if _, err := conn.Exec("DROP INDEX IF EXISTS " + idx); err != nil {
			return err
		}
	}
	if _, err := conn.Exec("CREATE UNIQUE INDEX IF NOT EXISTS ux_ssi_chave_full ON ssi(bic, moeda, produtos, preferencia)"); err != nil {
		return err
	}
	// EQ3 é chave alternativa (1:1 com o BIC); índice só para acelerar a consulta por EQ3.
	if _, err := conn.Exec("CREATE INDEX IF NOT EXISTS ix_ssi_eq3 ON ssi(eq3)"); err != nil {
		return err
	}
	// Nostro/Vostro e controle de MT670 (colunas com default próprio, fora do loop genérico).
	if existe, err := colunaExiste(conn, "ssi", "tipo"); err != nil {
		return err
	} else if !existe {
		if _, err := conn.Exec("ALTER TABLE ssi ADD COLUMN tipo TEXT NOT NULL DEFAULT 'VOSTRO'"); err != nil {
			return err
		}
	}
	if existe, err := colunaExiste(conn, "ssi", "mt670_pendente"); err != nil {
		return err
	} else if !existe {
		if _, err := conn.Exec("ALTER TABLE ssi ADD COLUMN mt670_pendente INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if existe, err := colunaExiste(conn, "ssi", "mt670_em"); err != nil {
		return err
	} else if !existe {
		if _, err := conn.Exec("ALTER TABLE ssi ADD COLUMN mt670_em TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	return nil
}

func colunaExiste(conn *sql.DB, tabela, coluna string) (bool, error) {
	rows, err := conn.Query("PRAGMA table_info(" + tabela + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var nome, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &nome, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if nome == coluna {
			return true, nil
		}
	}
	return false, rows.Err()
}
