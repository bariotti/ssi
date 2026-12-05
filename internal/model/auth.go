package model

import (
	"strings"
	"time"
)

// Papéis (RBAC). operador: importa MT671 / gera MT670 / atribui EQ3.
// maker: cria/edita/exclui solicitações. checker: aprova/rejeita.
// compliance: administra sanções. admin: administra usuários (e tudo).
const (
	PapelOperador   = "operador"
	PapelMaker      = "maker"
	PapelChecker    = "checker"
	PapelCompliance = "compliance"
	PapelAdmin      = "admin"
)

// PapeisValidos lista os papéis aceitos.
var PapeisValidos = []string{PapelOperador, PapelMaker, PapelChecker, PapelCompliance, PapelAdmin}

// Usuario é uma identidade com papéis (RBAC). SenhaHash/Salt nunca saem em JSON.
type Usuario struct {
	Login     string    `json:"login"`
	Nome      string    `json:"nome,omitempty"`
	Papeis    []string  `json:"papeis"`
	Ativo     bool      `json:"ativo"`
	CriadoEm  time.Time `json:"criado_em,omitempty"`
	SenhaHash string    `json:"-"`
	Salt      string    `json:"-"`
}

// TemPapel diz se o usuário tem o papel dado (admin tem todos).
func (u Usuario) TemPapel(papel string) bool {
	for _, p := range u.Papeis {
		if p == papel || p == PapelAdmin {
			return true
		}
	}
	return false
}

// NormalizarPapeis limpa, valida e deduplica a lista de papéis.
func NormalizarPapeis(ps []string) []string {
	visto := map[string]bool{}
	var out []string
	for _, p := range ps {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" || visto[p] {
			continue
		}
		for _, v := range PapeisValidos {
			if p == v {
				visto[p] = true
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// Alerta é uma notificação ativa para a mesa (bloqueios de MT671, sanções etc.).
type Alerta struct {
	ID       int64     `json:"id"`
	Em       time.Time `json:"em"`
	Tipo     string    `json:"tipo"`
	Mensagem string    `json:"mensagem"`
	SSIRef   string    `json:"ssi_ref,omitempty"`
	Lido     bool      `json:"lido"`
}
