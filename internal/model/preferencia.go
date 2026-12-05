package model

import "strings"

// Preferência de uso de uma SSI dentro de uma mesma CHAVE FORTE (BIC+moeda+produtos).
// Campo :22F::PREF da MT671 — o banco emissor ranqueia qual SSI os demais devem usar.
// A mesma chave forte pode ter no máximo UMA SSI por preferência (3 slots).
//
// NOTA (confirmar na doc SWIFT oficial — ver ADR-008): a pesquisa confirmou `PREF`;
// `ALT1`/`ALT2` e o encaixe exato do qualificador seguem para validação. Como é um
// domínio único, trocar os rótulos depois é trivial.
const (
	PrefPreferencial = "PREF" // SSI preferencial
	PrefAlt1         = "ALT1" // 1ª alternativa
	PrefAlt2         = "ALT2" // 2ª alternativa
)

type Preferencia struct {
	Codigo string `json:"codigo"`
	Rotulo string `json:"rotulo"`
}

// Preferencias é o domínio (ordenado por prioridade de uso).
var Preferencias = []Preferencia{
	{PrefPreferencial, "Preferencial"},
	{PrefAlt1, "1ª alternativa"},
	{PrefAlt2, "2ª alternativa"},
}

var prefSet = map[string]bool{PrefPreferencial: true, PrefAlt1: true, PrefAlt2: true}

// PreferenciaValida informa se o código pertence ao domínio.
func PreferenciaValida(c string) bool { return prefSet[c] }

// NormalizarPreferencia uppercasa e aplica o default (PREF).
func NormalizarPreferencia(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		return PrefPreferencial
	}
	return c
}

// OrdemPreferencia dá a prioridade de uso (PREF < ALT1 < ALT2) p/ ordenar a consulta.
func OrdemPreferencia(c string) int {
	switch c {
	case PrefPreferencial:
		return 0
	case PrefAlt1:
		return 1
	case PrefAlt2:
		return 2
	}
	return 9
}
