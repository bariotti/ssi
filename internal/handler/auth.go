package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ssi/internal/model"
)

type sessao struct {
	Login  string
	Papeis []string
	Exp    time.Time
}

func (s *sessao) temPapel(papel string) bool {
	for _, p := range s.Papeis {
		if p == papel || p == model.PapelAdmin {
			return true
		}
	}
	return false
}

type ctxChave int

const chaveSessao ctxChave = 0

func sessaoDe(r *http.Request) *sessao {
	if v, ok := r.Context().Value(chaveSessao).(*sessao); ok {
		return v
	}
	return nil
}

// publico diz quais caminhos dispensam autenticação (UI, health, login e estáticos).
func publico(path string) bool {
	return path == "/" || path == "/healthz" || path == "/api/v1/login" || !strings.HasPrefix(path, "/api/")
}

// comAuth exige um token válido (Authorization: Bearer) para as rotas /api/
// protegidas, injetando a sessão no contexto.
func (h *Handler) comAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if publico(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		s := h.sessaoDoToken(tokenDoReq(r))
		if s == nil {
			h.erro(w, http.StatusUnauthorized, "não autenticado (faça login)")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), chaveSessao, s)))
	})
}

func tokenDoReq(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func (h *Handler) sessaoDoToken(token string) *sessao {
	if token == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessoes[token]
	if s == nil {
		return nil
	}
	if time.Now().After(s.Exp) {
		delete(h.sessoes, token)
		return nil
	}
	return s
}

// exigePapel garante que o usuário autenticado tenha o papel; senão responde 403.
func (h *Handler) exigePapel(w http.ResponseWriter, r *http.Request, papel string) bool {
	s := sessaoDe(r)
	if s == nil {
		h.erro(w, http.StatusUnauthorized, "não autenticado")
		return false
	}
	if !s.temPapel(papel) {
		h.erro(w, http.StatusForbidden, "requer o papel: "+papel)
		return false
	}
	return true
}

// POST /api/v1/login {login,senha}
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var body struct {
		Login string `json:"login"`
		Senha string `json:"senha"`
	}
	if !h.decode(w, r, &body) {
		return
	}
	u, err := h.svc.Login(body.Login, body.Senha)
	if err != nil {
		h.resp(w, nil, err, http.StatusOK)
		return
	}
	tok := make([]byte, 32)
	rand.Read(tok)
	token := hex.EncodeToString(tok)
	h.mu.Lock()
	h.sessoes[token] = &sessao{Login: u.Login, Papeis: u.Papeis, Exp: time.Now().Add(12 * time.Hour)}
	h.mu.Unlock()
	h.resp(w, map[string]any{"token": token, "login": u.Login, "nome": u.Nome, "papeis": u.Papeis}, nil, http.StatusOK)
}

// POST /api/v1/logout
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if tok := tokenDoReq(r); tok != "" {
		h.mu.Lock()
		delete(h.sessoes, tok)
		h.mu.Unlock()
	}
	h.resp(w, map[string]any{"ok": true}, nil, http.StatusOK)
}

// GET /api/v1/me — usuário autenticado + papéis.
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	s := sessaoDe(r)
	if s == nil {
		h.erro(w, http.StatusUnauthorized, "não autenticado")
		return
	}
	h.resp(w, map[string]any{"login": s.Login, "papeis": s.Papeis}, nil, http.StatusOK)
}

// GET /api/v1/usuarios  |  POST /api/v1/usuarios {login,nome,senha,papeis,ativo}  (admin)
func (h *Handler) usuariosColecao(w http.ResponseWriter, r *http.Request) {
	if !h.exigePapel(w, r, model.PapelAdmin) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		lista, err := h.svc.ListarUsuarios()
		h.resp(w, lista, err, http.StatusOK)
	case http.MethodPost:
		var body struct {
			Login  string   `json:"login"`
			Nome   string   `json:"nome"`
			Senha  string   `json:"senha"`
			Papeis []string `json:"papeis"`
			Ativo  *bool    `json:"ativo"`
		}
		if !h.decode(w, r, &body) {
			return
		}
		ativo := true
		if body.Ativo != nil {
			ativo = *body.Ativo
		}
		u := model.Usuario{Login: body.Login, Nome: body.Nome, Papeis: body.Papeis, Ativo: ativo}
		err := h.svc.SalvarUsuario(u, body.Senha, ator(r))
		h.resp(w, map[string]any{"ok": err == nil}, err, http.StatusOK)
	default:
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

// GET /api/v1/alertas?nao_lidos=1  |  GET contagem via ?contar=1
func (h *Handler) alertasColecao(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if r.URL.Query().Get("contar") == "1" {
		n, err := h.svc.AlertasNaoLidos()
		h.resp(w, map[string]any{"nao_lidos": n}, err, http.StatusOK)
		return
	}
	lista, err := h.svc.ListarAlertas(r.URL.Query().Get("nao_lidos") == "1")
	h.resp(w, lista, err, http.StatusOK)
}

// POST /api/v1/alertas/{id}/lido
func (h *Handler) alertasItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	partes := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/alertas/"), "/"), "/")
	if len(partes) != 2 || partes[1] != "lido" {
		h.erro(w, http.StatusNotFound, "rota inválida")
		return
	}
	id, err := strconv.ParseInt(partes[0], 10, 64)
	if err != nil {
		h.erro(w, http.StatusBadRequest, "id inválido")
		return
	}
	err = h.svc.MarcarAlertaLido(id)
	h.resp(w, map[string]any{"ok": err == nil}, err, http.StatusOK)
}
