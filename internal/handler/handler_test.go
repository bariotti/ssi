package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ssi/internal/db"
	"ssi/internal/model"
	"ssi/internal/repository"
	"ssi/internal/service"
)

// ambiente sobe o stack completo (db -> repo -> service -> handler) num banco
// temporário, já com o admin semeado, e devolve um servidor HTTP de teste.
func ambiente(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	conn, err := db.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("abrir banco: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	svc := service.New(repository.New(conn))
	if err := svc.GarantirAdminInicial(); err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	h := New(svc, []byte("<html>ui</html>"))
	srv := httptest.NewServer(h.Rotas())
	t.Cleanup(srv.Close)
	return srv, svc
}

// req faz uma chamada HTTP e devolve status + corpo decodificado (quando JSON).
func req(t *testing.T, srv *httptest.Server, metodo, caminho, token string, corpo any) (int, map[string]any) {
	t.Helper()
	var body io.Reader
	if corpo != nil {
		b, _ := json.Marshal(corpo)
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequest(metodo, srv.URL+caminho, body)
	if err != nil {
		t.Fatalf("montar req: %v", err)
	}
	if corpo != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("executar req: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

// login devolve o token de um usuário (falha o teste se não autenticar).
func login(t *testing.T, srv *httptest.Server, usuario, senha string) string {
	t.Helper()
	st, m := req(t, srv, "POST", "/api/v1/login", "", map[string]string{"login": usuario, "senha": senha})
	if st != http.StatusOK || m["token"] == nil {
		t.Fatalf("login %s falhou: status=%d corpo=%v", usuario, st, m)
	}
	return m["token"].(string)
}

func TestAuthExigida(t *testing.T) {
	srv, _ := ambiente(t)
	// Sem token, uma rota protegida responde 401.
	if st, _ := req(t, srv, "GET", "/api/v1/ssi", "", nil); st != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem token, veio %d", st)
	}
	// A raiz (UI) é pública.
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("esperava 200 na raiz, veio %d", resp.StatusCode)
	}
}

func TestLoginEDashboard(t *testing.T) {
	srv, _ := ambiente(t)
	// Senha errada não autentica.
	if st, m := req(t, srv, "POST", "/api/v1/login", "", map[string]string{"login": "admin", "senha": "errada"}); st == http.StatusOK && m["token"] != nil {
		t.Fatal("não deveria autenticar com senha errada")
	}
	tok := login(t, srv, "admin", "admin")
	st, m := req(t, srv, "GET", "/api/v1/dashboard", tok, nil)
	if st != http.StatusOK {
		t.Fatalf("dashboard status=%d", st)
	}
	if _, ok := m["ssi_total"]; !ok {
		t.Fatalf("dashboard sem contador ssi_total: %v", m)
	}
}

func TestRBACNegaSemPapel(t *testing.T) {
	srv, svc := ambiente(t)
	// Cria um usuário só com papel 'operador' (não é maker).
	u := model.Usuario{Login: "op", Nome: "Operador", Papeis: []string{model.PapelOperador}, Ativo: true}
	if err := svc.SalvarUsuario(u, "op123", "admin"); err != nil {
		t.Fatalf("criar usuário op: %v", err)
	}
	tok := login(t, srv, "op", "op123")
	// POST /api/v1/ssi exige papel maker -> 403 para o operador.
	payload := model.SSI{BIC: "CITIUS33", Moeda: "EUR", Produtos: []string{"FOEX"}}
	if st, _ := req(t, srv, "POST", "/api/v1/ssi", tok, payload); st != http.StatusForbidden {
		t.Fatalf("esperava 403 para operador em POST /ssi, veio %d", st)
	}
	// admin (tem maker) consegue abrir a solicitação -> 202.
	adm := login(t, srv, "admin", "admin")
	if st, _ := req(t, srv, "POST", "/api/v1/ssi", adm, payload); st != http.StatusAccepted {
		t.Fatalf("esperava 202 para admin em POST /ssi, veio %d", st)
	}
}

func TestExportCSV(t *testing.T) {
	srv, _ := ambiente(t)
	tok := login(t, srv, "admin", "admin")
	r, _ := http.NewRequest("GET", srv.URL+"/api/v1/ssi/export?formato=csv", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("esperava text/csv, veio %q", ct)
	}
	raw, _ := io.ReadAll(resp.Body)
	if !strings.HasPrefix(string(raw), "id,bic,tipo") {
		t.Fatalf("cabeçalho CSV inesperado: %q", string(raw)[:min(40, len(raw))])
	}
}

func TestBackupSomenteAdmin(t *testing.T) {
	srv, svc := ambiente(t)
	// operador não pode gerar backup.
	u := model.Usuario{Login: "op2", Papeis: []string{model.PapelOperador}, Ativo: true}
	if err := svc.SalvarUsuario(u, "op123", "admin"); err != nil {
		t.Fatalf("criar op2: %v", err)
	}
	if st, _ := req(t, srv, "POST", "/api/v1/backup", login(t, srv, "op2", "op123"), nil); st != http.StatusForbidden {
		t.Fatalf("esperava 403 para operador em backup, veio %d", st)
	}
	// admin gera backup e recebe o caminho.
	st, m := req(t, srv, "POST", "/api/v1/backup", login(t, srv, "admin", "admin"), nil)
	if st != http.StatusOK || m["arquivo"] == nil || m["arquivo"].(string) == "" {
		t.Fatalf("backup admin falhou: status=%d corpo=%v", st, m)
	}
	t.Cleanup(func() { os.RemoveAll("backups") })
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
