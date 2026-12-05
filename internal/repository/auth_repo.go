package repository

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"ssi/internal/model"
)

// ---- Alertas ativos ----

func (r *Repo) CriarAlerta(tipo, mensagem, ssiRef string) error {
	_, err := r.db.Exec(`INSERT INTO alerta (em,tipo,mensagem,ssi_ref,lido) VALUES (?,?,?,?,0)`,
		fmtT(time.Now()), tipo, mensagem, ssiRef)
	return err
}

func (r *Repo) ListarAlertas(apenasNaoLidos bool, limite int) ([]model.Alerta, error) {
	if limite <= 0 {
		limite = 100
	}
	q := `SELECT id,em,tipo,mensagem,ssi_ref,lido FROM alerta`
	if apenasNaoLidos {
		q += ` WHERE lido=0`
	}
	q += ` ORDER BY id DESC LIMIT ?`
	rows, err := r.db.Query(q, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Alerta
	for rows.Next() {
		var a model.Alerta
		var em string
		var lido int
		if err := rows.Scan(&a.ID, &em, &a.Tipo, &a.Mensagem, &a.SSIRef, &lido); err != nil {
			return nil, err
		}
		a.Em = parseT(em)
		a.Lido = lido != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repo) ContarAlertasNaoLidos() (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(1) FROM alerta WHERE lido=0`).Scan(&n)
	return n, err
}

func (r *Repo) MarcarAlertaLido(id int64) error {
	_, err := r.db.Exec(`UPDATE alerta SET lido=1 WHERE id=?`, id)
	return err
}

// ---- Usuários (RBAC) ----

func hashSenha(salt, senha string) string {
	sum := sha256.Sum256([]byte(salt + "\x1f" + senha))
	return hex.EncodeToString(sum[:])
}

func novoSalt() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *Repo) ContarUsuarios() (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(1) FROM usuario`).Scan(&n)
	return n, err
}

// SalvarUsuario cria ou atualiza um usuário. Senha vazia mantém a atual (em update).
func (r *Repo) SalvarUsuario(u model.Usuario, senha string) error {
	login := strings.ToLower(strings.TrimSpace(u.Login))
	if login == "" {
		return model.ErrCampo("informe o login")
	}
	papeis := strings.Join(model.NormalizarPapeis(u.Papeis), ",")
	ativo := 0
	if u.Ativo {
		ativo = 1
	}
	existente, _ := r.ObterUsuario(login)
	if existente == nil {
		if senha == "" {
			return model.ErrCampo("informe a senha do novo usuário")
		}
		salt := novoSalt()
		_, err := r.db.Exec(`INSERT INTO usuario (login,nome,senha_hash,salt,papeis,ativo,criado_em) VALUES (?,?,?,?,?,?,?)`,
			login, strings.TrimSpace(u.Nome), hashSenha(salt, senha), salt, papeis, ativo, fmtT(time.Now()))
		return err
	}
	// Atualiza; troca a senha só se informada.
	if senha != "" {
		salt := novoSalt()
		if _, err := r.db.Exec(`UPDATE usuario SET senha_hash=?, salt=? WHERE login=?`, hashSenha(salt, senha), salt, login); err != nil {
			return err
		}
	}
	_, err := r.db.Exec(`UPDATE usuario SET nome=?, papeis=?, ativo=? WHERE login=?`,
		strings.TrimSpace(u.Nome), papeis, ativo, login)
	return err
}

func (r *Repo) ObterUsuario(login string) (*model.Usuario, error) {
	login = strings.ToLower(strings.TrimSpace(login))
	row := r.db.QueryRow(`SELECT login,nome,senha_hash,salt,papeis,ativo,criado_em FROM usuario WHERE login=?`, login)
	var u model.Usuario
	var papeis, criado string
	var ativo int
	err := row.Scan(&u.Login, &u.Nome, &u.SenhaHash, &u.Salt, &papeis, &ativo, &criado)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNaoEncontrado
	}
	if err != nil {
		return nil, err
	}
	u.Papeis = csvParaLista(papeis)
	u.Ativo = ativo != 0
	u.CriadoEm = parseT(criado)
	return &u, nil
}

func (r *Repo) ListarUsuarios() ([]model.Usuario, error) {
	rows, err := r.db.Query(`SELECT login,nome,papeis,ativo,criado_em FROM usuario ORDER BY login`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Usuario
	for rows.Next() {
		var u model.Usuario
		var papeis, criado string
		var ativo int
		if err := rows.Scan(&u.Login, &u.Nome, &papeis, &ativo, &criado); err != nil {
			return nil, err
		}
		u.Papeis = csvParaLista(papeis)
		u.Ativo = ativo != 0
		u.CriadoEm = parseT(criado)
		out = append(out, u)
	}
	return out, rows.Err()
}

// Autenticar valida login+senha; devolve o usuário (sem segredos) se bater e ativo.
func (r *Repo) Autenticar(login, senha string) (*model.Usuario, error) {
	u, err := r.ObterUsuario(login)
	if err != nil {
		return nil, model.ErrCampo("usuário ou senha inválidos")
	}
	if !u.Ativo {
		return nil, model.ErrCampo("usuário inativo")
	}
	calc := hashSenha(u.Salt, senha)
	if subtle.ConstantTimeCompare([]byte(calc), []byte(u.SenhaHash)) != 1 {
		return nil, model.ErrCampo("usuário ou senha inválidos")
	}
	u.SenhaHash, u.Salt = "", ""
	return u, nil
}
