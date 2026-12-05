package model

import (
	"sort"
	"strings"
)

// ProdutoCuringa é o code word "qualquer área de mercado" do campo :22F: da MT671
// (ISO 15022). Cobre todos os demais (superset de tudo) — RN-006.
const ProdutoCuringa = "ANYY"

// Produto é um code word do campo :22F: (Market Area Indicator) da MT671.
type Produto struct {
	Codigo  string   `json:"codigo"`
	Rotulo  string   `json:"rotulo"`
	Familia string   `json:"familia,omitempty"` // superset a que pertence, se houver
	Membros []string `json:"membros,omitempty"` // se for família, os códigos que cobre
}

// Produtos é o domínio do campo :22F: da MT671 (ISO 15022), ordenado com os mais
// relevantes para tesouraria primeiro. Fonte: referência pública ISO 15022
// (iotafinance) + usage rules do guia Category 6 da SWIFT. Confirmar com o banco.
var Produtos = []Produto{
	{Codigo: "ANYY", Rotulo: "Qualquer área de mercado (todos)"},
	{Codigo: "TREA", Rotulo: "Tesouraria (família)"},
	{Codigo: "FOEX", Rotulo: "Câmbio (FX)"},
	{Codigo: "NDLF", Rotulo: "NDF — Non Deliverable Forward"},
	{Codigo: "OPTI", Rotulo: "Opções (inclui câmbio e swap)"},
	{Codigo: "DERI", Rotulo: "Derivativos (futuros, opções, forwards, swaps)"},
	{Codigo: "MMKT", Rotulo: "Money Market (empréstimos e depósitos)"},
	{Codigo: "COMM", Rotulo: "Commodities (metais preciosos e outras)"},
	{Codigo: "LOAN", Rotulo: "Empréstimos e depósitos"},
	{Codigo: "SECU", Rotulo: "Títulos / valores mobiliários"},
	{Codigo: "CASH", Rotulo: "Caixa (movimentos bank-to-bank)"},
	{Codigo: "COPA", Rotulo: "Pagamentos comerciais"},
	{Codigo: "TFIN", Rotulo: "Trade Finance (família)"},
	{Codigo: "DOCC", Rotulo: "Créditos documentários"},
	{Codigo: "COLL", Rotulo: "Cobranças"},
	{Codigo: "GUAR", Rotulo: "Garantias"},
	{Codigo: "LETT", Rotulo: "Cartas de crédito"},
}

// Familias são os supersets do :22F: (usage rules do guia Category 6 da SWIFT).
var Familias = map[string][]string{
	"TREA": {"COMM", "DERI", "FOEX", "MMKT", "NDLF", "OPTI"},
	"TFIN": {"COLL", "DOCC", "GUAR", "LETT"},
}

var familiaDe = func() map[string]string {
	m := map[string]string{}
	for fam, filhos := range Familias {
		for _, c := range filhos {
			m[c] = fam
		}
	}
	return m
}()

var produtoSet = func() map[string]bool {
	m := make(map[string]bool, len(Produtos))
	for _, p := range Produtos {
		m[p.Codigo] = true
	}
	return m
}()

// ProdutoValido informa se o code word pertence ao domínio do :22F:.
func ProdutoValido(c string) bool { return produtoSet[c] }

// ProdutosDominio devolve o domínio enriquecido com família/membros (para o front).
func ProdutosDominio() []Produto {
	out := make([]Produto, len(Produtos))
	copy(out, Produtos)
	for i := range out {
		if fam, ok := familiaDe[out[i].Codigo]; ok {
			out[i].Familia = fam
		}
		if membros, ok := Familias[out[i].Codigo]; ok {
			out[i].Membros = membros
		}
	}
	return out
}

// Cobre informa se o conjunto de produtos de uma SSI cobre o alvo:
// match direto, via família (TREA/TFIN) ou via curinga ANYY (RN-006).
func Cobre(conjunto []string, alvo string) bool {
	alvo = strings.ToUpper(strings.TrimSpace(alvo))
	for _, c := range conjunto {
		if c == ProdutoCuringa || c == alvo {
			return true
		}
		for _, f := range Familias[c] {
			if f == alvo {
				return true
			}
		}
	}
	return false
}

// NormalizarProdutos limpa, uppercasa, remove duplicatas e ordena. Vazio => [ANYY].
func NormalizarProdutos(lista []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range lista {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	if len(out) == 0 {
		out = []string{ProdutoCuringa}
	}
	sort.Strings(out)
	return out
}

// ValidarProdutos aplica as usage rules do :22: (famílias/ANYY/duplicatas).
func ValidarProdutos(lista []string) error {
	if len(lista) == 0 {
		return ErrCampo("informe ao menos um produto (:22F)")
	}
	seen := map[string]bool{}
	for _, c := range lista {
		if !ProdutoValido(c) {
			return ErrCampo("produto inválido: " + c)
		}
		if seen[c] {
			return ErrCampo("produto duplicado: " + c)
		}
		seen[c] = true
	}
	if seen[ProdutoCuringa] && len(lista) > 1 {
		return ErrCampo("ANYY já cobre todos os mercados — não combine com outros produtos")
	}
	for _, c := range lista {
		for _, f := range Familias[c] {
			if seen[f] {
				return ErrCampo(c + " (família) já cobre " + f + " — não selecione os dois")
			}
		}
	}
	return nil
}
