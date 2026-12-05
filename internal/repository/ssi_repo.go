// Package repository implementa a persistência SQLite do domínio de SSI.
package repository

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ssi/internal/model"
)

func contem(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func csvParaLista(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ErrNaoEncontrado é devolvido quando a SSI/solicitação não existe.
var ErrNaoEncontrado = errors.New("não encontrado")

type Repo struct{ db *sql.DB }

func New(db *sql.DB) *Repo { return &Repo{db: db} }

const colunasSSI = `id,bic,moeda,produtos,preferencia,eq3,status,tipo,
	banqueiro_tipo,banqueiro_bic,banqueiro_nome,banqueiro_esquema,banqueiro_codigo,banqueiro_conta,banqueiro_contato,
	beneficiario_tipo,beneficiario_bic,beneficiario_nome,beneficiario_esquema,beneficiario_codigo,beneficiario_conta,beneficiario_contato,
	instrucoes,vigente_de,vigente_ate,origem,ref_mensagem,
	criado_em,criado_por,atualizado_em,atualizado_por,mt670_pendente,mt670_em`

func juntarLinhas(l []string) string { return strings.Join(l, "\n") }

// contatoJSON serializa o contato (:95a CONT) para a coluna de texto; vazio -> "".
func contatoJSON(c model.Contato) string {
	if c.Vazio() {
		return ""
	}
	b, _ := json.Marshal(c)
	return string(b)
}

func contatoDe(s string) model.Contato {
	var c model.Contato
	if strings.TrimSpace(s) != "" {
		json.Unmarshal([]byte(s), &c)
	}
	return c
}

func separarLinhas(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func fmtT(t time.Time) string { return t.UTC().Format(time.RFC3339) }
func parseT(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

type scanner interface{ Scan(...any) error }

func (r *Repo) scanSSI(row scanner) (model.SSI, error) {
	var s model.SSI
	var criado, atualizado string
	var prod string
	var pend int
	var mt670em string
	var bqTipo, bqBIC, bqNome, bqEsq, bqCod, bqConta, bqCont string
	var bnTipo, bnBIC, bnNome, bnEsq, bnCod, bnConta, bnCont string
	err := row.Scan(&s.ID, &s.BIC, &s.Moeda, &prod, &s.Preferencia, &s.EQ3, &s.Status, &s.Tipo,
		&bqTipo, &bqBIC, &bqNome, &bqEsq, &bqCod, &bqConta, &bqCont,
		&bnTipo, &bnBIC, &bnNome, &bnEsq, &bnCod, &bnConta, &bnCont,
		&s.Instrucoes, &s.VigenteDe, &s.VigenteAte, &s.Origem, &s.RefMensagem,
		&criado, &s.CriadoPor, &atualizado, &s.AtualizadoPor, &pend, &mt670em)
	if err != nil {
		return s, err
	}
	if s.Tipo == "" {
		s.Tipo = model.SSIVostro
	}
	s.MT670Pendente = pend != 0
	s.MT670Em = mt670em
	s.Produtos = csvParaLista(prod)
	s.Banqueiro = model.Persona{Tipo: bqTipo, BIC: bqBIC, Nome: separarLinhas(bqNome), Esquema: bqEsq, Codigo: bqCod, Conta: bqConta, Contato: contatoDe(bqCont)}
	s.Beneficiario = model.Persona{Tipo: bnTipo, BIC: bnBIC, Nome: separarLinhas(bnNome), Esquema: bnEsq, Codigo: bnCod, Conta: bnConta, Contato: contatoDe(bnCont)}
	s.CriadoEm, s.AtualizadoEm = parseT(criado), parseT(atualizado)
	return s, nil
}

func (r *Repo) carregarIntermediarios(id int64) ([]model.Intermediario, error) {
	rows, err := r.db.Query(`SELECT ordem,tipo,bic,nome,esquema,codigo,conta,contato FROM ssi_intermediario WHERE ssi_id=? ORDER BY ordem`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Intermediario
	for rows.Next() {
		var it model.Intermediario
		var tipo, bic, nome, esq, cod, conta, cont string
		if err := rows.Scan(&it.Ordem, &tipo, &bic, &nome, &esq, &cod, &conta, &cont); err != nil {
			return nil, err
		}
		it.Persona = model.Persona{Tipo: tipo, BIC: bic, Nome: separarLinhas(nome), Esquema: esq, Codigo: cod, Conta: conta, Contato: contatoDe(cont)}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Consultar aplica os filtros de RF-001..003. produto "" = todos; produto X inclui ALL (RN-006).
func (r *Repo) Consultar(bic, moeda, produto, eq3 string, semEQ3, incluirInativas bool) ([]model.SSI, error) {
	var where []string
	var args []any
	if bic = strings.ToUpper(strings.TrimSpace(bic)); bic != "" {
		where = append(where, "bic=?")
		args = append(args, bic)
	}
	if eq3 = strings.ToUpper(strings.TrimSpace(eq3)); eq3 != "" {
		where = append(where, "eq3=?")
		args = append(args, eq3)
	}
	if semEQ3 {
		// Pendência de EQ3 é sobre contrapartes; SSI NOSTRO (nossa) não tem EQ3.
		where = append(where, "(eq3 IS NULL OR eq3='')")
		where = append(where, "tipo<>?")
		args = append(args, model.SSINostro)
	}
	if moeda = strings.ToUpper(strings.TrimSpace(moeda)); moeda != "" {
		where = append(where, "moeda=?")
		args = append(args, moeda)
	}
	if !incluirInativas {
		where = append(where, "status=?")
		args = append(args, model.SSIAtiva)
		// Vigência efetiva (RN-012): só SSI vigente hoje (datas ISO comparam como texto).
		hoje := time.Now().UTC().Format("2006-01-02")
		where = append(where, "(vigente_de='' OR vigente_de<=?)")
		args = append(args, hoje)
		where = append(where, "(vigente_ate='' OR vigente_ate>=?)")
		args = append(args, hoje)
	}
	q := "SELECT " + colunasSSI + " FROM ssi"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY bic, moeda, produtos, CASE preferencia WHEN 'PREF' THEN 0 WHEN 'ALT1' THEN 1 WHEN 'ALT2' THEN 2 ELSE 9 END"
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SSI
	for rows.Next() {
		s, err := r.scanSSI(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Filtro por cobertura de produto: match direto, via família ou via ANYY (RN-006).
	if produto = strings.ToUpper(strings.TrimSpace(produto)); produto != "" {
		var filtrado []model.SSI
		for _, s := range out {
			if model.Cobre(s.Produtos, produto) {
				filtrado = append(filtrado, s)
			}
		}
		sort.SliceStable(filtrado, func(i, j int) bool {
			return contem(filtrado[i].Produtos, produto) && !contem(filtrado[j].Produtos, produto)
		})
		out = filtrado
	}
	for i := range out {
		if out[i].Intermediarios, err = r.carregarIntermediarios(out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Backup gera um snapshot consistente do banco em `destino` usando VACUUM INTO
// (lê sob transação, sem travar escritas por muito tempo). O arquivo destino
// não pode existir — o SQLite recusa sobrescrever.
func (r *Repo) Backup(destino string) error {
	// VACUUM INTO não aceita parâmetro vinculado; o destino é controlado pela
	// aplicação (não vem do usuário), então interpolamos com aspas escapadas.
	alvo := strings.ReplaceAll(destino, "'", "''")
	_, err := r.db.Exec("VACUUM INTO '" + alvo + "'")
	return err
}

// Resumo agrega contadores para o painel inicial (dashboard).
func (r *Repo) Resumo() (map[string]int, error) {
	hoje := time.Now().UTC().Format("2006-01-02")
	um := func(q string, args ...any) (int, error) {
		var n int
		err := r.db.QueryRow(q, args...).Scan(&n)
		return n, err
	}
	res := map[string]int{}
	type par struct {
		chave string
		q     string
		args  []any
	}
	vigente := "status='" + model.SSIAtiva + "' AND (vigente_de='' OR vigente_de<=?) AND (vigente_ate='' OR vigente_ate>=?)"
	consultas := []par{
		{"ssi_total", "SELECT COUNT(*) FROM ssi", nil},
		{"ssi_ativas", "SELECT COUNT(*) FROM ssi WHERE " + vigente, []any{hoje, hoje}},
		{"ssi_nostro", "SELECT COUNT(*) FROM ssi WHERE tipo=? AND " + vigente, []any{model.SSINostro, hoje, hoje}},
		{"ssi_vostro", "SELECT COUNT(*) FROM ssi WHERE tipo<>? AND " + vigente, []any{model.SSINostro, hoje, hoje}},
		{"sem_eq3", "SELECT COUNT(*) FROM ssi WHERE (eq3 IS NULL OR eq3='') AND tipo<>? AND " + vigente, []any{model.SSINostro, hoje, hoje}},
		{"mt670_pendentes", "SELECT COUNT(*) FROM ssi WHERE tipo=? AND mt670_pendente=1 AND status=?", []any{model.SSINostro, model.SSIAtiva}},
		{"solic_pendentes", "SELECT COUNT(*) FROM solicitacao WHERE status=?", []any{model.SolicPendente}},
		{"sancoes", "SELECT COUNT(*) FROM bic_bloqueado", nil},
		{"alertas_nao_lidos", "SELECT COUNT(*) FROM alerta WHERE lido=0", nil},
	}
	for _, c := range consultas {
		n, err := um(c.q, c.args...)
		if err != nil {
			return nil, err
		}
		res[c.chave] = n
	}
	return res, nil
}

// ObterPorID carrega uma SSI com a cadeia de intermediários.
func (r *Repo) ObterPorID(id int64) (*model.SSI, error) {
	row := r.db.QueryRow("SELECT "+colunasSSI+" FROM ssi WHERE id=?", id)
	s, err := r.scanSSI(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNaoEncontrado
	}
	if err != nil {
		return nil, err
	}
	if s.Intermediarios, err = r.carregarIntermediarios(s.ID); err != nil {
		return nil, err
	}
	return &s, nil
}

// PreferenciasDaChave devolve as preferências já cadastradas para uma chave forte
// (bic+moeda+produtos canônico). Usada para criticar/guiar o cadastro manual.
func (r *Repo) PreferenciasDaChave(bic, moeda, produtos string) ([]string, error) {
	rows, err := r.db.Query(`SELECT preferencia FROM ssi WHERE bic=? AND moeda=? AND produtos=? ORDER BY preferencia`,
		strings.ToUpper(strings.TrimSpace(bic)), strings.ToUpper(strings.TrimSpace(moeda)), produtos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ConflitoEQ3 valida a relação 1:1 entre EQ3 e BIC: um EQ3 não pode pertencer a
// dois BICs, e um BIC não pode ter dois EQ3. Devolve mensagem de conflito ou "".
// excetoID ignora a própria SSI (em alteração). EQ3 vazio nunca conflita.
func (r *Repo) ConflitoEQ3(bic, eq3 string, excetoID int64) (string, error) {
	bic = strings.ToUpper(strings.TrimSpace(bic))
	eq3 = strings.ToUpper(strings.TrimSpace(eq3))
	if eq3 == "" {
		return "", nil
	}
	var outroBIC string
	err := r.db.QueryRow(`SELECT bic FROM ssi WHERE eq3=? AND bic<>? AND id<>? LIMIT 1`, eq3, bic, excetoID).Scan(&outroBIC)
	if err == nil {
		return fmt.Sprintf("o ID EQ3 %s já pertence à contraparte %s", eq3, outroBIC), nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	var outroEQ3 string
	err = r.db.QueryRow(`SELECT eq3 FROM ssi WHERE bic=? AND eq3<>'' AND eq3<>? AND id<>? LIMIT 1`, bic, eq3, excetoID).Scan(&outroEQ3)
	if err == nil {
		return fmt.Sprintf("a contraparte %s já possui o ID EQ3 %s; use o mesmo", bic, outroEQ3), nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return "", nil
}

// RefMT671JaProcessada diz se já arquivamos uma mensagem MT671 com essa referência
// (:20C::SEME) — base da idempotência: a mesma mensagem não é reprocessada.
func (r *Repo) RefMT671JaProcessada(ref string) (bool, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return false, nil
	}
	var n int
	err := r.db.QueryRow(`SELECT COUNT(1) FROM mensagem_bruta WHERE ref_mensagem=? AND origem LIKE 'MT671%'`, ref).Scan(&n)
	return n > 0, err
}

// ObterPorChave carrega a SSI de uma chave natural (bic+moeda+produtos+preferência).
func (r *Repo) ObterPorChave(bic, moeda, produtos, preferencia string) (*model.SSI, error) {
	id, ok, err := r.idPorChave(r.db, strings.ToUpper(strings.TrimSpace(bic)), strings.ToUpper(strings.TrimSpace(moeda)), produtos, preferencia)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNaoEncontrado
	}
	return r.ObterPorID(id)
}

// ChaveEhNostro diz se a chave natural já pertence a uma SSI NOSTRO (nossa).
// Usado na ingestão MT671 para NUNCA deixar uma mensagem externa sobrescrever
// uma instrução nossa.
func (r *Repo) ChaveEhNostro(bic, moeda, produtos, preferencia string) (bool, error) {
	var tipo string
	err := r.db.QueryRow(`SELECT tipo FROM ssi WHERE bic=? AND moeda=? AND produtos=? AND preferencia=?`,
		strings.ToUpper(strings.TrimSpace(bic)), strings.ToUpper(strings.TrimSpace(moeda)), produtos, preferencia).Scan(&tipo)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return tipo == model.SSINostro, nil
}

// ListarMT670Pendentes lista as SSIs NOSTRO que aguardam geração/envio de MT670.
func (r *Repo) ListarMT670Pendentes() ([]model.SSI, error) {
	rows, err := r.db.Query("SELECT "+colunasSSI+" FROM ssi WHERE tipo=? AND mt670_pendente=1 ORDER BY atualizado_em DESC", model.SSINostro)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SSI
	for rows.Next() {
		s, err := r.scanSSI(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Intermediarios, err = r.carregarIntermediarios(out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// MarcarMT670Enviada zera a pendência, registra quando a MT670 foi gerada e
// vincula a mensagem gerada à SSI (para exibir a original na tela de detalhes).
func (r *Repo) MarcarMT670Enviada(ssiID, msgID int64, quando string) error {
	_, err := r.db.Exec(`UPDATE ssi SET mt670_pendente=0, mt670_em=?, mensagem_bruta_id=? WHERE id=?`, quando, msgID, ssiID)
	return err
}

func (r *Repo) idPorChave(q interface {
	QueryRow(string, ...any) *sql.Row
}, bic, moeda, produtos, preferencia string) (int64, bool, error) {
	var id int64
	err := q.QueryRow(`SELECT id FROM ssi WHERE bic=? AND moeda=? AND produtos=? AND preferencia=?`, bic, moeda, produtos, preferencia).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// Salvar é o FUNIL ÚNICO de escrita (ADR-001). Com ssi.ID>0 atualiza a linha
// (permite mudar a chave); com ID=0 faz upsert pela chave natural. Grava a
// cadeia de intermediários e um snapshot em ssi_versao (RF-030). Tudo em uma tx.
func (r *Repo) Salvar(s model.SSI, origem, ref, ator string) (*model.SSI, error) {
	s.Normalizar()
	if err := s.Validar(); err != nil {
		return nil, err
	}
	if origem != "" {
		s.Origem = origem
	}
	if s.Origem == "" {
		s.Origem = model.OrigemManual
	}
	s.RefMensagem = ref
	agora := fmtT(time.Now())

	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	id := s.ID
	if id == 0 {
		if existente, ok, err := r.idPorChave(tx, s.BIC, s.Moeda, strings.Join(s.Produtos, ","), s.Preferencia); err != nil {
			return nil, err
		} else if ok {
			id = existente
		}
	}
	// A MT671 chega sem EQ3; nunca apagar o EQ3 já atribuído a uma SSI existente.
	if id != 0 && strings.TrimSpace(s.EQ3) == "" {
		var atual string
		tx.QueryRow(`SELECT eq3 FROM ssi WHERE id=?`, id).Scan(&atual)
		s.EQ3 = atual
	}

	// SSI NOSTRO (nova ou alterada) sempre fica pendente de notificação MT670 ao mercado.
	pend := 0
	if s.Tipo == model.SSINostro {
		pend = 1
	}

	if id == 0 {
		res, err := tx.Exec(`INSERT INTO ssi
			(bic,moeda,produtos,preferencia,eq3,status,tipo,mt670_pendente,
			 banqueiro_tipo,banqueiro_bic,banqueiro_nome,banqueiro_esquema,banqueiro_codigo,banqueiro_conta,banqueiro_contato,
			 beneficiario_tipo,beneficiario_bic,beneficiario_nome,beneficiario_esquema,beneficiario_codigo,beneficiario_conta,beneficiario_contato,
			 instrucoes,vigente_de,vigente_ate,
			 origem,ref_mensagem,criado_em,criado_por,atualizado_em,atualizado_por)
			VALUES (?,?,?,?,?,?,?,?, ?,?,?,?,?,?,?, ?,?,?,?,?,?,?, ?,?,?, ?,?,?,?,?,?)`,
			s.BIC, s.Moeda, strings.Join(s.Produtos, ","), s.Preferencia, s.EQ3, s.Status, s.Tipo, pend,
			s.Banqueiro.Tipo, s.Banqueiro.BIC, juntarLinhas(s.Banqueiro.Nome), s.Banqueiro.Esquema, s.Banqueiro.Codigo, s.Banqueiro.Conta, contatoJSON(s.Banqueiro.Contato),
			s.Beneficiario.Tipo, s.Beneficiario.BIC, juntarLinhas(s.Beneficiario.Nome), s.Beneficiario.Esquema, s.Beneficiario.Codigo, s.Beneficiario.Conta, contatoJSON(s.Beneficiario.Contato),
			s.Instrucoes, s.VigenteDe, s.VigenteAte,
			s.Origem, s.RefMensagem, agora, ator, agora, ator)
		if err != nil {
			return nil, traduzErro(err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return nil, err
		}
	} else {
		_, err := tx.Exec(`UPDATE ssi SET bic=?,moeda=?,produtos=?,preferencia=?,eq3=?,status=?,tipo=?,mt670_pendente=?,
			banqueiro_tipo=?,banqueiro_bic=?,banqueiro_nome=?,banqueiro_esquema=?,banqueiro_codigo=?,banqueiro_conta=?,banqueiro_contato=?,
			beneficiario_tipo=?,beneficiario_bic=?,beneficiario_nome=?,beneficiario_esquema=?,beneficiario_codigo=?,beneficiario_conta=?,beneficiario_contato=?,
			instrucoes=?,vigente_de=?,vigente_ate=?,
			origem=?,ref_mensagem=?,atualizado_em=?,atualizado_por=? WHERE id=?`,
			s.BIC, s.Moeda, strings.Join(s.Produtos, ","), s.Preferencia, s.EQ3, s.Status, s.Tipo, pend,
			s.Banqueiro.Tipo, s.Banqueiro.BIC, juntarLinhas(s.Banqueiro.Nome), s.Banqueiro.Esquema, s.Banqueiro.Codigo, s.Banqueiro.Conta, contatoJSON(s.Banqueiro.Contato),
			s.Beneficiario.Tipo, s.Beneficiario.BIC, juntarLinhas(s.Beneficiario.Nome), s.Beneficiario.Esquema, s.Beneficiario.Codigo, s.Beneficiario.Conta, contatoJSON(s.Beneficiario.Contato),
			s.Instrucoes, s.VigenteDe, s.VigenteAte,
			s.Origem, s.RefMensagem, agora, ator, id)
		if err != nil {
			return nil, traduzErro(err)
		}
	}

	// Substitui a cadeia de intermediários.
	if _, err := tx.Exec(`DELETE FROM ssi_intermediario WHERE ssi_id=?`, id); err != nil {
		return nil, err
	}
	for _, it := range s.Intermediarios {
		if _, err := tx.Exec(`INSERT INTO ssi_intermediario (ssi_id,ordem,tipo,bic,nome,esquema,codigo,conta,contato) VALUES (?,?,?,?,?,?,?,?,?)`,
			id, it.Ordem, it.Tipo, it.BIC, juntarLinhas(it.Nome), it.Esquema, it.Codigo, it.Conta, contatoJSON(it.Contato)); err != nil {
			return nil, err
		}
	}

	// Snapshot de versão.
	s.ID = id
	var proxima int
	tx.QueryRow(`SELECT COALESCE(MAX(versao),0)+1 FROM ssi_versao WHERE ssi_id=?`, id).Scan(&proxima)
	snap, _ := json.Marshal(s)
	if _, err := tx.Exec(`INSERT INTO ssi_versao (ssi_id,versao,snapshot,origem,ref_mensagem,criado_em,criado_por)
		VALUES (?,?,?,?,?,?,?)`, id, proxima, string(snap), s.Origem, ref, agora, ator); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.ObterPorID(id)
}

// ExcluirPorID remove a SSI (cascata nos intermediários).
func (r *Repo) ExcluirPorID(id int64) error {
	res, err := r.db.Exec(`DELETE FROM ssi WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

// ListarVersoes devolve o histórico de uma SSI (mais recente primeiro).
func (r *Repo) ListarVersoes(id int64) ([]model.Versao, error) {
	rows, err := r.db.Query(`SELECT versao,snapshot,origem,ref_mensagem,criado_em,criado_por
		FROM ssi_versao WHERE ssi_id=? ORDER BY versao DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Versao
	for rows.Next() {
		var v model.Versao
		var snap, criado string
		if err := rows.Scan(&v.Versao, &snap, &v.Origem, &v.RefMensagem, &criado, &v.CriadoPor); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(snap), &v.Snapshot)
		v.CriadoEm = parseT(criado)
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---- Solicitações (maker-checker) ----

func (r *Repo) CriarSolicitacao(s model.Solicitacao) (int64, error) {
	payload, _ := json.Marshal(s.Payload)
	var ssiID any
	if s.SSIID != nil {
		ssiID = *s.SSIID
	}
	res, err := r.db.Exec(`INSERT INTO solicitacao (operacao,ssi_id,payload,status,maker,criado_em)
		VALUES (?,?,?,?,?,?)`, s.Operacao, ssiID, string(payload), model.SolicPendente, s.Maker, fmtT(time.Now()))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *Repo) ObterSolicitacao(id int64) (*model.Solicitacao, error) {
	row := r.db.QueryRow(`SELECT id,operacao,ssi_id,payload,status,maker,checker,motivo,criado_em,decidido_em
		FROM solicitacao WHERE id=?`, id)
	return r.scanSolic(row)
}

func (r *Repo) scanSolic(row scanner) (*model.Solicitacao, error) {
	var s model.Solicitacao
	var payload, criado string
	var ssiID sql.NullInt64
	var checker, motivo sql.NullString
	var decidido sql.NullString
	err := row.Scan(&s.ID, &s.Operacao, &ssiID, &payload, &s.Status, &s.Maker, &checker, &motivo, &criado, &decidido)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNaoEncontrado
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(payload), &s.Payload)
	if ssiID.Valid {
		s.SSIID = &ssiID.Int64
	}
	s.Checker, s.Motivo = checker.String, motivo.String
	s.CriadoEm = parseT(criado)
	if decidido.Valid && decidido.String != "" {
		t := parseT(decidido.String)
		s.DecididoEm = &t
	}
	return &s, nil
}

func (r *Repo) ListarSolicitacoes(status string) ([]model.Solicitacao, error) {
	q := `SELECT id,operacao,ssi_id,payload,status,maker,checker,motivo,criado_em,decidido_em FROM solicitacao`
	var args []any
	if status != "" {
		q += " WHERE status=?"
		args = append(args, status)
	}
	q += " ORDER BY id DESC"
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Solicitacao
	for rows.Next() {
		s, err := r.scanSolic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *Repo) DecidirSolicitacao(id int64, status, checker, motivo string) error {
	res, err := r.db.Exec(`UPDATE solicitacao SET status=?,checker=?,motivo=?,decidido_em=? WHERE id=? AND status=?`,
		status, checker, motivo, fmtT(time.Now()), id, model.SolicPendente)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("solicitação %d não está pendente", id)
	}
	return nil
}

// ---- Auditoria ----

func (r *Repo) Auditar(ev model.EventoAuditoria) error {
	var ssiID any
	ssiStr := ""
	if ev.SSIID != nil {
		ssiID = *ev.SSIID
		ssiStr = strconv.FormatInt(*ev.SSIID, 10)
	}
	em := fmtT(time.Now())
	// Encadeamento: hash(prev_hash + campos) — adulterar um evento quebra a cadeia.
	var prev string
	r.db.QueryRow(`SELECT hash FROM auditoria ORDER BY id DESC LIMIT 1`).Scan(&prev)
	h := hashAudit(prev, em, ev.Ator, ev.Acao, ssiStr, ev.Detalhe, ev.Dados)
	_, err := r.db.Exec(`INSERT INTO auditoria (em,ator,acao,ssi_id,detalhe,dados,prev_hash,hash) VALUES (?,?,?,?,?,?,?,?)`,
		em, ev.Ator, ev.Acao, ssiID, ev.Detalhe, ev.Dados, prev, h)
	return err
}

// hashAudit calcula o SHA-256 (hex) de um evento, encadeado ao hash anterior.
func hashAudit(prev, em, ator, acao, ssiID, detalhe, dados string) string {
	sum := sha256.Sum256([]byte(prev + "\x1f" + em + "\x1f" + ator + "\x1f" + acao + "\x1f" + ssiID + "\x1f" + detalhe + "\x1f" + dados))
	return hex.EncodeToString(sum[:])
}

// VerificarAuditoria recomputa a cadeia de hashes. Devolve (ok, idDoPrimeiroEventoAdulterado).
func (r *Repo) VerificarAuditoria() (bool, int64, error) {
	rows, err := r.db.Query(`SELECT id,em,ator,acao,ssi_id,detalhe,dados,prev_hash,hash FROM auditoria ORDER BY id`)
	if err != nil {
		return false, 0, err
	}
	defer rows.Close()
	prev := ""
	for rows.Next() {
		var id int64
		var em, ator, acao, detalhe, dados, ph, h string
		var ssiID sql.NullInt64
		if err := rows.Scan(&id, &em, &ator, &acao, &ssiID, &detalhe, &dados, &ph, &h); err != nil {
			return false, 0, err
		}
		ssiStr := ""
		if ssiID.Valid {
			ssiStr = strconv.FormatInt(ssiID.Int64, 10)
		}
		if ph != prev || hashAudit(prev, em, ator, acao, ssiStr, detalhe, dados) != h {
			return false, id, nil
		}
		prev = h
	}
	return true, 0, rows.Err()
}

func (r *Repo) ListarAuditoria(limite int) ([]model.EventoAuditoria, error) {
	if limite <= 0 {
		limite = 200
	}
	rows, err := r.db.Query(`SELECT id,em,ator,acao,ssi_id,detalhe,dados,prev_hash,hash FROM auditoria ORDER BY id DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.EventoAuditoria
	for rows.Next() {
		var ev model.EventoAuditoria
		var em string
		var ssiID sql.NullInt64
		if err := rows.Scan(&ev.ID, &em, &ev.Ator, &ev.Acao, &ssiID, &ev.Detalhe, &ev.Dados, &ev.PrevHash, &ev.Hash); err != nil {
			return nil, err
		}
		ev.Em = parseT(em)
		if ssiID.Valid {
			ev.SSIID = &ssiID.Int64
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// VincularMensagem associa uma SSI à mensagem bruta que a gerou.
func (r *Repo) VincularMensagem(ssiID, msgID int64) error {
	_, err := r.db.Exec(`UPDATE ssi SET mensagem_bruta_id=? WHERE id=?`, msgID, ssiID)
	return err
}

// MensagemDaSSI devolve a mensagem original de uma SSI (nil se cadastro manual).
func (r *Repo) MensagemDaSSI(ssiID int64) (*model.MensagemBruta, error) {
	var mbID sql.NullInt64
	err := r.db.QueryRow(`SELECT mensagem_bruta_id FROM ssi WHERE id=?`, ssiID).Scan(&mbID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNaoEncontrado
	}
	if err != nil {
		return nil, err
	}
	if !mbID.Valid {
		return nil, nil
	}
	var m model.MensagemBruta
	var rec string
	err = r.db.QueryRow(`SELECT id,recebida_em,ref_mensagem,conteudo,origem FROM mensagem_bruta WHERE id=?`, mbID.Int64).
		Scan(&m.ID, &rec, &m.Ref, &m.Conteudo, &m.Origem)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.RecebidaEm = parseT(rec)
	return &m, nil
}

// ---- Triagem de sanções / embargo (denylist de BICs) ----

// ListarBICsBloqueados devolve a lista de restrição.
func (r *Repo) ListarBICsBloqueados() ([]model.BICBloqueado, error) {
	rows, err := r.db.Query(`SELECT bic,motivo,criado_em,criado_por FROM bic_bloqueado ORDER BY bic`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.BICBloqueado
	for rows.Next() {
		var b model.BICBloqueado
		var criado string
		if err := rows.Scan(&b.BIC, &b.Motivo, &criado, &b.CriadoPor); err != nil {
			return nil, err
		}
		b.CriadoEm = parseT(criado)
		out = append(out, b)
	}
	return out, rows.Err()
}

// BloquearBIC adiciona (ou atualiza o motivo de) um BIC na lista de restrição.
func (r *Repo) BloquearBIC(bic, motivo, ator string) error {
	bic = strings.ToUpper(strings.TrimSpace(bic))
	if bic == "" {
		return model.ErrCampo("informe o BIC a bloquear")
	}
	_, err := r.db.Exec(`INSERT INTO bic_bloqueado (bic,motivo,criado_em,criado_por) VALUES (?,?,?,?)
		ON CONFLICT(bic) DO UPDATE SET motivo=excluded.motivo`, bic, strings.TrimSpace(motivo), fmtT(time.Now()), ator)
	return err
}

// DesbloquearBIC remove um BIC da lista de restrição.
func (r *Repo) DesbloquearBIC(bic string) error {
	_, err := r.db.Exec(`DELETE FROM bic_bloqueado WHERE bic=?`, strings.ToUpper(strings.TrimSpace(bic)))
	return err
}

// TriagemBICs devolve o primeiro BIC da lista que esteja restrito (e o motivo),
// ou "" se nenhum. Consulta em um único SELECT.
func (r *Repo) TriagemBICs(bics []string) (string, string, error) {
	var limpos []any
	visto := map[string]bool{}
	for _, b := range bics {
		b = strings.ToUpper(strings.TrimSpace(b))
		if b == "" || visto[b] {
			continue
		}
		visto[b] = true
		limpos = append(limpos, b)
	}
	if len(limpos) == 0 {
		return "", "", nil
	}
	ph := strings.TrimRight(strings.Repeat("?,", len(limpos)), ",")
	var bic, motivo string
	err := r.db.QueryRow(`SELECT bic,motivo FROM bic_bloqueado WHERE bic IN (`+ph+`) LIMIT 1`, limpos...).Scan(&bic, &motivo)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	return bic, motivo, nil
}

// SalvarMensagemBruta arquiva a mensagem recebida (RF-021).
func (r *Repo) SalvarMensagemBruta(ref, conteudo, origem string) (int64, error) {
	res, err := r.db.Exec(`INSERT INTO mensagem_bruta (recebida_em,ref_mensagem,conteudo,origem) VALUES (?,?,?,?)`,
		fmtT(time.Now()), ref, conteudo, origem)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func traduzErro(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "unique"):
		return model.ErrCampo("já existe SSI com essa chave (BIC+moeda+produto)")
	case strings.Contains(msg, "EQ3 ja pertence"):
		return model.ErrCampo("o ID EQ3 já pertence a outra contraparte (restrição do banco)")
	case strings.Contains(msg, "ja possui outro EQ3"):
		return model.ErrCampo("a contraparte já possui outro ID EQ3 (restrição do banco)")
	}
	return err
}
