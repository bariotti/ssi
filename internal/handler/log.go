package handler

import (
	"log/slog"
	"net/http"
	"time"
)

// capturaStatus embrulha o ResponseWriter para registrar o código HTTP emitido.
type capturaStatus struct {
	http.ResponseWriter
	status int
}

func (c *capturaStatus) WriteHeader(code int) {
	c.status = code
	c.ResponseWriter.WriteHeader(code)
}

// comLog registra cada requisição (método, caminho, status, duração, ator)
// de forma estruturada (slog). Nunca loga corpo nem segredos.
func (h *Handler) comLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ini := time.Now()
		cs := &capturaStatus{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(cs, r)
		// Resolve o usuário pela sessão (o contexto injetado por comAuth fica no
		// request interno; aqui olhamos o token direto para o log de acesso).
		login := ator(r)
		if s := h.sessaoDoToken(tokenDoReq(r)); s != nil {
			login = s.Login
		}
		slog.Info("http",
			"metodo", r.Method,
			"caminho", r.URL.Path,
			"status", cs.status,
			"ms", time.Since(ini).Milliseconds(),
			"ator", login,
		)
	})
}
