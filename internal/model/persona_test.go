package model

import (
	"strings"
	"testing"
)

// Valida os limites de preenchimento do campo :95a (95P/95Q/95R) da MT671.
func TestPersonaLimites(t *testing.T) {
	okP := Persona{Tipo: Ident95P, BIC: "deutdeff"} // 8, minúsculo
	okP.Normalizar()
	if err := okP.Validar("x"); err != nil || okP.BIC != "DEUTDEFF" {
		t.Fatalf("95P de 8 deveria passar e normalizar: %v (%q)", err, okP.BIC)
	}
	badP := Persona{Tipo: Ident95P, BIC: "ABC"}
	badP.Normalizar()
	if badP.Validar("x") == nil {
		t.Fatal("95P com 3 caracteres deveria falhar")
	}

	okQ := Persona{Tipo: Ident95Q, Nome: []string{"BANCO EXEMPLO SA", "AV PAULISTA 1000"}}
	okQ.Normalizar()
	if err := okQ.Validar("x"); err != nil {
		t.Fatalf("95Q válido falhou: %v", err)
	}
	badQ := Persona{Tipo: Ident95Q, Nome: []string{strings.Repeat("A", 36)}}
	badQ.Normalizar()
	if badQ.Validar("x") == nil {
		t.Fatal("linha de 36 caracteres deveria falhar (95Q)")
	}

	okR := Persona{Tipo: Ident95R, Esquema: "USABA", Codigo: "021000021"}
	okR.Normalizar()
	if err := okR.Validar("x"); err != nil {
		t.Fatalf("95R válido (ABA) falhou: %v", err)
	}
	badR := Persona{Tipo: Ident95R, Codigo: "021000021"} // sem esquema
	badR.Normalizar()
	if badR.Validar("x") == nil {
		t.Fatal("95R sem data source scheme deveria falhar")
	}
}
