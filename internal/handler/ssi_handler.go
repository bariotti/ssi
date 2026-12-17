// Package handler expõe a API REST (JSON) e serve a UI.
package handler

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"ssi/internal/model"
	"ssi/internal/mt671"
	"ssi/internal/repository"
	"ssi/internal/service"
)

type Handler struct {
	svc      *service.Service
	ui       []byte
	mu       sync.Mutex
	sessoes  map[string]*sessao // token -> sessão
}

func New(svc *service.Service, ui []byte) *Handler {
	return &Handler{svc: svc, ui: ui, sessoes: map[string]*sessao{}}
}

// Rotas monta o roteador. ServeMux casa o padrão mais longo, então a rota
// exata importar-mt671 vence a subárvore "/api/v1/ssi/".
func (h *Handler) Rotas() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/login", h.login)
	mux.HandleFunc("/api/v1/logout", h.logout)
	mux.HandleFunc("/api/v1/me", h.me)
	mux.HandleFunc("/api/v1/usuarios", h.usuariosColecao)
	mux.HandleFunc("/api/v1/alertas", h.alertasColecao)
	mux.HandleFunc("/api/v1/alertas/", h.alertasItem)
	mux.HandleFunc("/api/v1/dashboard", h.dashboard)
	mux.HandleFunc("/api/v1/ssi", h.ssiColecao)
	mux.HandleFunc("/api/v1/ssi/export", h.ssiExport)
	mux.HandleFunc("/api/v1/ssi/importar-mt671", h.importarMT671)
	mux.HandleFunc("/api/v1/mt671/preview", h.mt671Preview)
	mux.HandleFunc("/api/v1/ssi/", h.ssiItem)
	mux.HandleFunc("/api/v1/solicitacoes", h.solicitacoesColecao)
	mux.HandleFunc("/api/v1/solicitacoes/", h.solicitacoesItem)
	mux.HandleFunc("/api/v1/auditoria", h.auditoria)
	mux.HandleFunc("/api/v1/auditoria/verificar", h.auditoriaVerificar)
	mux.HandleFunc("/api/v1/produtos", h.produtos)
	mux.HandleFunc("/api/v1/moedas", h.moedas)
	mux.HandleFunc("/api/v1/preferencias", h.preferencias)
	mux.HandleFunc("/api/v1/ssi/chave", h.chave)
	mux.HandleFunc("/api/v1/mt670/pendentes", h.mt670Pendentes)
	mux.HandleFunc("/api/v1/mt670/gerar/", h.mt670Gerar)
	mux.HandleFunc("/api/v1/sancoes", h.sancoesColecao)
	mux.HandleFunc("/api/v1/sancoes/", h.sancoesItem)
	mux.HandleFunc("/api/v1/backup", h.backup)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("/", h.raiz)
	return h.comLog(h.comAuth(mux))
}

func (h *Handler) raiz(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(h.ui)
}

// GET /api/v1/dashboard — contadores agregados para o painel inicial.
func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	res, err := h.svc.Resumo()
	h.resp(w, res, err, http.StatusOK)
}

// GET /api/v1/ssi/export?formato=csv|json&bic=&moeda=&produto=&todos=
// Exporta o conjunto consultado (mesmos filtros de /api/v1/ssi).
func (h *Handler) ssiExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	q := r.URL.Query()
	lista, err := h.svc.Consultar(q.Get("bic"), q.Get("moeda"), q.Get("produto"), q.Get("eq3"), q.Get("sem_eq3") == "1", q.Get("todos") == "1")
	if err != nil {
		h.resp(w, nil, err, http.StatusOK)
		return
	}
	if strings.ToLower(q.Get("formato")) == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="ssi-export.json"`)
		json.NewEncoder(w).Encode(lista)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="ssi-export.csv"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"id", "bic", "tipo", "eq3", "moeda", "produtos", "preferencia", "banqueiro", "beneficiario", "vigente_de", "vigente_ate", "status", "origem"})
	for _, s := range lista {
		cw.Write([]string{
			strconv.FormatInt(s.ID, 10), s.BIC, s.Tipo, s.EQ3, s.Moeda,
			strings.Join(s.Produtos, " "), s.Preferencia,
			s.Banqueiro.BIC, s.Beneficiario.BIC,
			s.VigenteDe, s.VigenteAte, s.Status, s.Origem,
		})
	}
	cw.Flush()
}

// GET /api/v1/ssi?bic=&moeda=&produto=&todos=  |  POST /api/v1/ssi (solicitar cadastro)
func (h *Handler) ssiColecao(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		lista, err := h.svc.Consultar(q.Get("bic"), q.Get("moeda"), q.Get("produto"), q.Get("eq3"), q.Get("sem_eq3") == "1", q.Get("todos") == "1")
		h.resp(w, lista, err, http.StatusOK)
	case http.MethodPost:
		if !h.exigePapel(w, r, model.PapelMaker) {
			return
		}
		var payload model.SSI
		if !h.decode(w, r, &payload) {
			return
		}
		id, err := h.svc.SolicitarCriar(payload, ator(r))
		h.resp(w, map[string]any{"solicitacao_id": id, "status": "pendente"}, err, http.StatusAccepted)
	default:
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

// GET/PUT/DELETE /api/v1/ssi/{id}  |  GET /api/v1/ssi/{id}/versoes
func (h *Handler) ssiItem(w http.ResponseWriter, r *http.Request) {
	resto := strings.TrimPrefix(r.URL.Path, "/api/v1/ssi/")
	partes := strings.Split(strings.Trim(resto, "/"), "/")
	id, err := strconv.ParseInt(partes[0], 10, 64)
	if err != nil {
		h.erro(w, http.StatusBadRequest, "id inválido")
		return
	}

	if len(partes) == 2 && partes[1] == "versoes" {
		v, err := h.svc.Versoes(id)
		h.resp(w, v, err, http.StatusOK)
		return
	}
	if len(partes) == 2 && partes[1] == "mensagem" {
		m, err := h.svc.MensagemDaSSI(id)
		h.resp(w, m, err, http.StatusOK)
		return
	}

	switch r.Method {
	case http.MethodGet:
		s, err := h.svc.Obter(id)
		h.resp(w, s, err, http.StatusOK)
	case http.MethodPut:
		if !h.exigePapel(w, r, model.PapelMaker) {
			return
		}
		var payload model.SSI
		if !h.decode(w, r, &payload) {
			return
		}
		solic, err := h.svc.SolicitarAlterar(id, payload, ator(r))
		h.resp(w, map[string]any{"solicitacao_id": solic, "status": "pendente"}, err, http.StatusAccepted)
	case http.MethodDelete:
		if !h.exigePapel(w, r, model.PapelMaker) {
			return
		}
		solic, err := h.svc.SolicitarExcluir(id, ator(r))
		h.resp(w, map[string]any{"solicitacao_id": solic, "status": "pendente"}, err, http.StatusAccepted)
	default:
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

// GET /api/v1/solicitacoes?status=
func (h *Handler) solicitacoesColecao(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	lista, err := h.svc.ListarSolicitacoes(r.URL.Query().Get("status"))
	h.resp(w, lista, err, http.StatusOK)
}

// POST /api/v1/solicitacoes/{id}/aprovar | /rejeitar
func (h *Handler) solicitacoesItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	resto := strings.TrimPrefix(r.URL.Path, "/api/v1/solicitacoes/")
	partes := strings.Split(strings.Trim(resto, "/"), "/")
	if len(partes) != 2 {
		h.erro(w, http.StatusBadRequest, "rota inválida")
		return
	}
	id, err := strconv.ParseInt(partes[0], 10, 64)
	if err != nil {
		h.erro(w, http.StatusBadRequest, "id inválido")
		return
	}
	if !h.exigePapel(w, r, model.PapelChecker) {
		return
	}
	switch partes[1] {
	case "aprovar":
		err = h.svc.Aprovar(id, ator(r))
	case "rejeitar":
		var body struct {
			Motivo string `json:"motivo"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		err = h.svc.Rejeitar(id, ator(r), body.Motivo)
	default:
		h.erro(w, http.StatusNotFound, "ação desconhecida")
		return
	}
	h.resp(w, map[string]any{"ok": err == nil}, err, http.StatusOK)
}

// POST /api/v1/ssi/importar-mt671  (JSON agora; text/plain = item 1 -> 501)
func (h *Handler) importarMT671(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if !h.exigePapel(w, r, model.PapelOperador) {
		return
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			RefMensagem string      `json:"ref_mensagem"`
			SSIs        []model.SSI `json:"ssis"`
		}
		if !h.decode(w, r, &body) {
			return
		}
		res, err := h.svc.ImportarMT671JSON(body.RefMensagem, body.SSIs, ator(r))
		h.resp(w, res, err, http.StatusOK)
		return
	}
	// Texto SWIFT cru.
	texto, _ := io.ReadAll(r.Body)
	res, err := h.svc.ImportarMT671Texto(string(texto), ator(r))
	h.resp(w, res, err, http.StatusOK)
}

// GET /api/v1/produtos — domínio do campo :22F: da MT671 (fonte única p/ front e parser).
func (h *Handler) produtos(w http.ResponseWriter, _ *http.Request) {
	h.resp(w, model.ProdutosDominio(), nil, http.StatusOK)
}

// GET /api/v1/moedas — domínio de moedas ISO 4217 (fonte única p/ o front).
func (h *Handler) moedas(w http.ResponseWriter, _ *http.Request) {
	h.resp(w, model.Moedas, nil, http.StatusOK)
}

// GET /api/v1/preferencias — domínio de preferência (:22F::PREF: PREF/ALT1/ALT2).
func (h *Handler) preferencias(w http.ResponseWriter, _ *http.Request) {
	h.resp(w, model.Preferencias, nil, http.StatusOK)
}

// GET /api/v1/ssi/chave?bic=&moeda=&produtos=FOEX,SECU — slots de preferência ocupados/livres.
func (h *Handler) chave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	q := r.URL.Query()
	var produtos []string
	if p := strings.TrimSpace(q.Get("produtos")); p != "" {
		produtos = strings.Split(p, ",")
	}
	info, err := h.svc.ChaveInfo(q.Get("bic"), q.Get("moeda"), produtos)
	h.resp(w, info, err, http.StatusOK)
}

// POST /api/v1/mt671/preview (text/plain) — traduz a MT671 sem gravar.
func (h *Handler) mt671Preview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	texto, _ := io.ReadAll(r.Body)
	res, err := h.svc.PreviewMT671(string(texto))
	h.resp(w, res, err, http.StatusOK)
}

// GET /api/v1/mt670/pendentes — SSIs NOSTRO aguardando geração de MT670.
func (h *Handler) mt670Pendentes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	lista, err := h.svc.MT670Pendentes()
	h.resp(w, lista, err, http.StatusOK)
}

// POST /api/v1/mt670/gerar/{id} — gera e arquiva a MT670 de uma SSI NOSTRO.
func (h *Handler) mt670Gerar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if !h.exigePapel(w, r, model.PapelOperador) {
		return
	}
	resto := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/mt670/gerar/"), "/")
	id, err := strconv.ParseInt(resto, 10, 64)
	if err != nil {
		h.erro(w, http.StatusBadRequest, "id inválido")
		return
	}
	msg, err := h.svc.GerarMT670(id, ator(r), r.URL.Query().Get("acao"))
	h.resp(w, msg, err, http.StatusOK)
}

// GET /api/v1/sancoes  |  POST /api/v1/sancoes {bic,motivo}
func (h *Handler) sancoesColecao(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		lista, err := h.svc.ListarSancoes()
		h.resp(w, lista, err, http.StatusOK)
	case http.MethodPost:
		if !h.exigePapel(w, r, model.PapelCompliance) {
			return
		}
		var body struct {
			BIC    string `json:"bic"`
			Motivo string `json:"motivo"`
		}
		if !h.decode(w, r, &body) {
			return
		}
		err := h.svc.BloquearBIC(body.BIC, body.Motivo, ator(r))
		h.resp(w, map[string]any{"ok": err == nil}, err, http.StatusOK)
	default:
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

// DELETE /api/v1/sancoes/{bic}
func (h *Handler) sancoesItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if !h.exigePapel(w, r, model.PapelCompliance) {
		return
	}
	bic := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/sancoes/"), "/")
	err := h.svc.DesbloquearBIC(bic, ator(r))
	h.resp(w, map[string]any{"ok": err == nil}, err, http.StatusOK)
}

func (h *Handler) auditoria(w http.ResponseWriter, r *http.Request) {
	limite, _ := strconv.Atoi(r.URL.Query().Get("limite"))
	lista, err := h.svc.Auditoria(limite)
	h.resp(w, lista, err, http.StatusOK)
}

// POST /api/v1/backup — snapshot do banco (admin). Devolve o caminho gravado.
func (h *Handler) backup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.erro(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if !h.exigePapel(w, r, model.PapelAdmin) {
		return
	}
	caminho, err := h.svc.Backup(ator(r))
	h.resp(w, map[string]any{"arquivo": caminho}, err, http.StatusOK)
}

// GET /api/v1/auditoria/verificar — recomputa a cadeia de hashes da trilha.
func (h *Handler) auditoriaVerificar(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.VerificarAuditoria()
	h.resp(w, res, err, http.StatusOK)
}

// ---- helpers ----

func ator(r *http.Request) string {
	if s := sessaoDe(r); s != nil && s.Login != "" {
		return s.Login
	}
	if u := strings.TrimSpace(r.Header.Get("X-Usuario")); u != "" {
		return u
	}
	return strings.TrimSpace(r.URL.Query().Get("ator"))
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		h.erro(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return false
	}
	return true
}

// resp escreve v em caso de sucesso ou mapeia o erro para o status adequado.
func (h *Handler) resp(w http.ResponseWriter, v any, err error, okStatus int) {
	if err != nil {
		var ec model.ErrCampo
		switch {
		case errors.Is(err, repository.ErrNaoEncontrado):
			h.erro(w, http.StatusNotFound, err.Error())
		case errors.Is(err, mt671.ErrNaoImplementado):
			h.erro(w, http.StatusNotImplemented, err.Error())
		case errors.As(err, &ec):
			h.erro(w, http.StatusBadRequest, err.Error())
		default:
			h.erro(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(okStatus)
	json.NewEncoder(w).Encode(v)
}

func (h *Handler) erro(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"erro": msg})
}
