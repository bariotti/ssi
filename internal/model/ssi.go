// Package model define o domínio de SSI (Standing Settlement Instructions)
// de contrapartes. Veja docs/especificacao.md.
package model

import (
	"fmt"
	"strings"
	"time"
)

// Status de uma SSI.
const (
	SSIAtiva   = "ativa"
	SSIInativa = "inativa"
)

// Origem de uma SSI / alteração.
const (
	OrigemManual = "MANUAL"
	OrigemMT671  = "MT671"
)

// Tipo de uma SSI (RN-011):
//   VOSTRO — instrução de uma contraparte (recebida por MT671 ou cadastrada); default.
//   NOSTRO — instrução da nossa própria instituição; nunca chega por MT671. Quando
//            nasce/é alterada, o mercado é notificado via MT670 (gera MT671 na SWIFT).
const (
	SSIVostro = "VOSTRO"
	SSINostro = "NOSTRO"
)

// Operações solicitadas no fluxo maker-checker.
const (
	OpCriar   = "criar"
	OpAlterar = "alterar"
	OpExcluir = "excluir"
)

// Função da mensagem MT671/MT670 (campo :23G:).
const (
	FuncNEWM = "NEWM" // nova notificação
	FuncCANC = "CANC" // cancelamento (inativa a SSI)
	FuncAMND = "AMND" // emenda (altera)
	FuncREPL = "REPL" // substituição
)

// Status de uma solicitação (maker-checker).
const (
	SolicPendente  = "pendente"
	SolicAprovada  = "aprovada"
	SolicRejeitada = "rejeitada"
)

// limEQ3 limita o tamanho do ID corporativo da contraparte.
const limEQ3 = 35

// Intermediario é um elo da cadeia de liquidação (máx. 2 — CSHPRTY da MT671).
// Embute Persona: os campos :95a (tipo/bic/nome/esquema/codigo/conta) ficam
// achatados no JSON junto de "ordem".
type Intermediario struct {
	Ordem   int `json:"ordem"`
	Persona
}

// SSI é a instrução de liquidação de uma contraparte.
// Chave natural: BIC + Moeda + Produto (RN-001).
type SSI struct {
	ID      int64  `json:"id"`
	BIC      string   `json:"bic"`      // contraparte
	EQ3      string   `json:"eq3,omitempty"` // ID corporativo interno da contraparte (chave alternativa 1:1 com o BIC)
	Moeda    string   `json:"moeda"`    // ISO 4217
	Produtos    []string `json:"produtos"`    // :22F: market areas (ANYY/TREA/FOEX/...); repetível
	Preferencia string   `json:"preferencia"` // :22F::PREF — PREF|ALT1|ALT2 (slot na chave forte)
	Status      string   `json:"status"`
	Tipo        string   `json:"tipo"` // VOSTRO (contraparte) | NOSTRO (nossa instituição)

	// Cadeia de liquidação: Contraparte -> Intermediario(s) -> Banqueiro.
	// Cada persona é identificada por :95a (95P/95Q/95R). A contraparte é o
	// próprio BIC acima (chave natural); banqueiro e intermediários são personas.
	Intermediarios []Intermediario `json:"intermediarios,omitempty"`
	Banqueiro      Persona         `json:"banqueiro"` // Account With Institution (:95a ACCW)

	Beneficiario Persona `json:"beneficiario"` // Beneficiary (:95a BENM)
	Instrucoes   string  `json:"instrucoes,omitempty"` // narrativa livre (campo 72/70E)

	VigenteDe  string `json:"vigente_de,omitempty"`  // YYYY-MM-DD
	VigenteAte string `json:"vigente_ate,omitempty"` // YYYY-MM-DD

	Origem      string `json:"origem"`
	RefMensagem string `json:"ref_mensagem,omitempty"`

	// Controle de notificação ao mercado (apenas NOSTRO). Campos de leitura,
	// gerenciados pelo repositório — não entram no funil de escrita normal.
	MT670Pendente bool   `json:"mt670_pendente,omitempty"` // precisa gerar/enviar MT670
	MT670Em       string `json:"mt670_em,omitempty"`       // quando a última MT670 foi gerada

	CriadoEm      time.Time `json:"criado_em"`
	CriadoPor     string    `json:"criado_por,omitempty"`
	AtualizadoEm  time.Time `json:"atualizado_em"`
	AtualizadoPor string    `json:"atualizado_por,omitempty"`
}

// Normalizar aplica RN-002 (chave em maiúsculas e sem espaços) e defaults.
func (s *SSI) Normalizar() {
	s.BIC = strings.ToUpper(strings.TrimSpace(s.BIC))
	s.EQ3 = strings.ToUpper(strings.TrimSpace(s.EQ3))
	s.Moeda = strings.ToUpper(strings.TrimSpace(s.Moeda))
	s.Produtos = NormalizarProdutos(s.Produtos)
	s.Preferencia = NormalizarPreferencia(s.Preferencia)
	if s.Status == "" {
		s.Status = SSIAtiva
	}
	s.Tipo = strings.ToUpper(strings.TrimSpace(s.Tipo))
	if s.Tipo == "" {
		s.Tipo = SSIVostro
	}
	s.Banqueiro.Normalizar()
	s.Beneficiario.Normalizar()
	for i := range s.Intermediarios {
		s.Intermediarios[i].Persona.Normalizar()
		s.Intermediarios[i].Ordem = i + 1
	}
}

// Validar retorna erro de domínio quando a chave natural está incompleta.
func (s *SSI) Validar() error {
	if s.BIC == "" {
		return ErrCampo("bic obrigatório")
	}
	if s.Moeda == "" {
		return ErrCampo("moeda obrigatória")
	}
	if len(s.EQ3) > limEQ3 {
		return ErrCampo("ID EQ3 excede 35 caracteres")
	}
	if s.EQ3 != "" && strings.ContainsAny(s.EQ3, " \t") {
		return ErrCampo("ID EQ3 não pode conter espaços")
	}
	if err := ValidarProdutos(s.Produtos); err != nil {
		return err
	}
	if !PreferenciaValida(s.Preferencia) {
		return ErrCampo("preferência inválida (use PREF, ALT1 ou ALT2)")
	}
	if s.Tipo != SSIVostro && s.Tipo != SSINostro {
		return ErrCampo("tipo inválido (use VOSTRO ou NOSTRO)")
	}
	if len(s.Intermediarios) > 2 {
		return ErrCampo("máximo de 2 intermediários (bloco CSHPRTY da MT671)")
	}
	if !s.Banqueiro.Vazia() {
		if err := s.Banqueiro.Validar("banqueiro"); err != nil {
			return err
		}
	}
	if !s.Beneficiario.Vazia() {
		if err := s.Beneficiario.Validar("beneficiário"); err != nil {
			return err
		}
	}
	for i := range s.Intermediarios {
		if err := s.Intermediarios[i].Persona.Validar(fmt.Sprintf("intermediário %d", i+1)); err != nil {
			return err
		}
	}
	return nil
}

// ErrCampo é um erro de validação de domínio.
type ErrCampo string

func (e ErrCampo) Error() string { return string(e) }

// Solicitacao representa uma mudança manual pendente de aprovação (maker-checker).
type Solicitacao struct {
	ID         int64      `json:"id"`
	Operacao   string     `json:"operacao"`        // criar|alterar|excluir
	SSIID      *int64     `json:"ssi_id,omitempty"` // alvo (alterar/excluir)
	Payload    SSI        `json:"payload"`          // estado proposto
	Status     string     `json:"status"`
	Maker      string     `json:"maker"`
	Checker    string     `json:"checker,omitempty"`
	Motivo     string     `json:"motivo,omitempty"`
	CriadoEm   time.Time  `json:"criado_em"`
	DecididoEm *time.Time `json:"decidido_em,omitempty"`
}

// EventoAuditoria é uma entrada da trilha global, encadeada por hash (imutável).
type EventoAuditoria struct {
	ID       int64     `json:"id"`
	Em       time.Time `json:"em"`
	Ator     string    `json:"ator"`
	Acao     string    `json:"acao"`
	SSIID    *int64    `json:"ssi_id,omitempty"`
	Detalhe  string    `json:"detalhe,omitempty"`
	Dados    string    `json:"dados,omitempty"` // JSON livre
	PrevHash string    `json:"prev_hash,omitempty"`
	Hash     string    `json:"hash,omitempty"` // SHA-256 do evento + prev_hash
}

// Versao é um snapshot imutável de uma SSI (RF-030).
type Versao struct {
	Versao      int       `json:"versao"`
	Snapshot    SSI       `json:"snapshot"`
	Origem      string    `json:"origem"`
	RefMensagem string    `json:"ref_mensagem,omitempty"`
	CriadoEm    time.Time `json:"criado_em"`
	CriadoPor   string    `json:"criado_por,omitempty"`
}
