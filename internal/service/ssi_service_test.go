package service

import (
	"os"
	"path/filepath"
	"testing"

	"ssi/internal/db"
	"ssi/internal/model"
	"ssi/internal/repository"
)

func novoSvc(t *testing.T) *Service {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), "teste.db")
	conn, err := db.Abrir(caminho)
	if err != nil {
		t.Fatalf("abrir: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return New(repository.New(conn))
}

// MT671 aplica direto (sem aprovação), casa pela chave natural e versiona (RN-004/RN-007).
func TestMT671AplicaDiretoEVersiona(t *testing.T) {
	s := novoSvc(t)
	ssi := model.SSI{BIC: "chasus33", Moeda: "usd", Produtos: []string{"foex"},
		Banqueiro: model.Persona{Tipo: model.Ident95P, BIC: "CHASUS33XXX", Conta: "111"}}

	out, err := s.ImportarMT671JSON("MT671-1", []model.SSI{ssi}, "swift")
	if err != nil {
		t.Fatalf("importar: %v", err)
	}
	if len(out) != 1 || out[0].BIC != "CHASUS33" || len(out[0].Produtos) != 1 || out[0].Produtos[0] != "FOEX" || out[0].Origem != model.OrigemMT671 {
		t.Fatalf("normalização/origem erradas: %+v", out)
	}

	// Reimportar a MESMA chave com conta nova deve ALTERAR (não duplicar) e gerar v2.
	ssi2 := ssi
	ssi2.Banqueiro.Conta = "222"
	if _, err := s.ImportarMT671JSON("MT671-2", []model.SSI{ssi2}, "swift"); err != nil {
		t.Fatalf("reimportar: %v", err)
	}
	lista, _ := s.Consultar("CHASUS33", "USD", "FOEX", "", false, false)
	if len(lista) != 1 {
		t.Fatalf("esperava 1 SSI (upsert por chave), veio %d", len(lista))
	}
	if lista[0].Banqueiro.Conta != "222" {
		t.Fatalf("conta não atualizada: %q", lista[0].Banqueiro.Conta)
	}
	vs, _ := s.Versoes(lista[0].ID)
	if len(vs) != 2 {
		t.Fatalf("esperava 2 versões, veio %d", len(vs))
	}
}

// Manual: cria solicitação, só vale depois de aprovada por OUTRO usuário (RN-003/RN-005).
func TestManualMakerChecker(t *testing.T) {
	s := novoSvc(t)
	solic, err := s.SolicitarCriar(model.SSI{BIC: "DEUTDEFF", Moeda: "EUR", Produtos: []string{"ANYY"},
		Banqueiro: model.Persona{Tipo: model.Ident95P, BIC: "DEUTDEFFXXX"}}, "alice")
	if err != nil {
		t.Fatalf("solicitar: %v", err)
	}
	// Ainda não gravou.
	if lista, _ := s.Consultar("DEUTDEFF", "", "", "", false, false); len(lista) != 0 {
		t.Fatalf("não devia haver SSI antes da aprovação")
	}
	// Maker não pode aprovar a si mesmo.
	if err := s.Aprovar(solic, "alice"); err == nil {
		t.Fatalf("maker-checker falhou: alice aprovou a própria solicitação")
	}
	// Outro usuário aprova.
	if err := s.Aprovar(solic, "bob"); err != nil {
		t.Fatalf("aprovar: %v", err)
	}
	lista, _ := s.Consultar("DEUTDEFF", "EUR", "", "", false, false)
	if len(lista) != 1 || lista[0].Origem != model.OrigemManual {
		t.Fatalf("SSI manual não gravada corretamente: %+v", lista)
	}
}

// Consulta por produto específico resolve ANYY (curinga) como fallback, específico primeiro (RN-006).
func TestConsultaResolveProdutoCuringa(t *testing.T) {
	s := novoSvc(t)
	s.ImportarMT671JSON("m1", []model.SSI{{BIC: "BARCGB22", Moeda: "GBP", Produtos: []string{"ANYY"}}}, "swift")
	s.ImportarMT671JSON("m2", []model.SSI{{BIC: "BARCGB22", Moeda: "GBP", Produtos: []string{"FOEX"}}}, "swift")

	lista, _ := s.Consultar("BARCGB22", "GBP", "FOEX", "", false, false)
	if len(lista) != 2 {
		t.Fatalf("esperava FOEX + ANYY (cobertura), veio %d", len(lista))
	}
	if lista[0].Produtos[0] != "FOEX" {
		t.Fatalf("match direto deveria vir primeiro, veio %+v", lista[0].Produtos)
	}
	// Produto sem match específico cai só no ANYY (curinga).
	lista, _ = s.Consultar("BARCGB22", "GBP", "SECU", "", false, false)
	if len(lista) != 1 || lista[0].Produtos[0] != "ANYY" {
		t.Fatalf("esperava só ANYY, veio %+v", lista)
	}
}

// A cadeia CSHPRTY aceita no máximo 2 intermediários (RN-010).
func TestLimiteDoisIntermediarios(t *testing.T) {
	s := novoSvc(t)
	tres := []model.Intermediario{{Persona: model.Persona{BIC: "AAAAAAAA"}}, {Persona: model.Persona{BIC: "BBBBBBBB"}}, {Persona: model.Persona{BIC: "CCCCCCCC"}}}
	_, err := s.SolicitarCriar(model.SSI{BIC: "DEUTDEFF", Moeda: "EUR", Produtos: []string{"FOEX"}, Intermediarios: tres}, "alice")
	if err == nil {
		t.Fatal("deveria rejeitar 3 intermediários")
	}
	dois := []model.Intermediario{{Persona: model.Persona{BIC: "AAAAAAAA"}}, {Persona: model.Persona{BIC: "BBBBBBBB"}}}
	if _, err := s.SolicitarCriar(model.SSI{BIC: "DEUTDEFF", Moeda: "EUR", Produtos: []string{"FOEX"}, Intermediarios: dois}, "alice"); err != nil {
		t.Fatalf("2 intermediários deveriam ser aceitos: %v", err)
	}
}

// Chave forte: mesma (BIC+moeda+produtos) não repete preferência; alternativas coexistem.
func TestChaveFortePreferencia(t *testing.T) {
	s := novoSvc(t)
	base := model.SSI{BIC: "DEUTDEFF", Moeda: "EUR", Produtos: []string{"FOEX"},
		Banqueiro: model.Persona{Tipo: model.Ident95P, BIC: "DEUTDEFFXXX"}}

	id1, err := s.SolicitarCriar(base, "alice") // nasce PREF (default)
	if err != nil {
		t.Fatalf("criar PREF: %v", err)
	}
	if err := s.Aprovar(id1, "bob"); err != nil {
		t.Fatalf("aprovar: %v", err)
	}
	// 2º PREF na mesma chave forte → deve criticar
	if _, err := s.SolicitarCriar(base, "alice"); err == nil {
		t.Fatal("deveria criticar PREF duplicado na mesma chave forte")
	}
	// ALT1 na mesma chave forte → permitido (slot livre)
	alt := base
	alt.Preferencia = "ALT1"
	if _, err := s.SolicitarCriar(alt, "alice"); err != nil {
		t.Fatalf("ALT1 deveria ser permitido na chave forte: %v", err)
	}
}

func TestMain(m *testing.M) { os.Exit(m.Run()) }
