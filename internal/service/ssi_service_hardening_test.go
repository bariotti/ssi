package service

import (
	"strings"
	"testing"

	"ssi/internal/model"
)

// Triagem de sanções: BIC restrito barra cadastro manual e importação MT671.
func TestTriagemSancao(t *testing.T) {
	s := novoSvc(t)
	if err := s.BloquearBIC("evilbank", "OFAC SDN", "compliance"); err != nil {
		t.Fatalf("bloquear: %v", err)
	}
	// Manual com banqueiro restrito -> erro.
	_, err := s.SolicitarCriar(model.SSI{BIC: "DEUTDEFF", Moeda: "EUR", Produtos: []string{"FOEX"},
		Banqueiro: model.Persona{Tipo: model.Ident95P, BIC: "EVILBANK"}}, "alice")
	if err == nil || !strings.Contains(err.Error(), "restrição") {
		t.Fatalf("esperava bloqueio por sanção, veio: %v", err)
	}
	// MT671 com contraparte restrita -> não aplica.
	out, err := s.ImportarMT671JSON("REF-SANC", []model.SSI{{BIC: "EVILBANK", Moeda: "USD", Produtos: []string{"FOEX"}}}, "swift")
	if err != nil {
		t.Fatalf("importar: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("SSI sancionada não deveria ser aplicada, aplicou %d", len(out))
	}
	// Após liberar, passa.
	if err := s.DesbloquearBIC("EVILBANK", "compliance"); err != nil {
		t.Fatalf("liberar: %v", err)
	}
	out, _ = s.ImportarMT671JSON("REF-SANC-2", []model.SSI{{BIC: "EVILBANK", Moeda: "USD", Produtos: []string{"FOEX"}}}, "swift")
	if len(out) != 1 {
		t.Fatalf("após liberar deveria aplicar, veio %d", len(out))
	}
}

// Idempotência: a mesma referência (SEME) não é reprocessada.
func TestMT671Idempotencia(t *testing.T) {
	s := novoSvc(t)
	if _, err := s.ImportarMT671JSON("REF-DUP", []model.SSI{{BIC: "BARCGB22", Moeda: "GBP", Produtos: []string{"FOEX"}}}, "swift"); err != nil {
		t.Fatalf("1ª importação: %v", err)
	}
	_, err := s.ImportarMT671JSON("REF-DUP", []model.SSI{{BIC: "BARCGB22", Moeda: "GBP", Produtos: []string{"FOEX"}}}, "swift")
	if err == nil || !strings.Contains(err.Error(), "duplicada") {
		t.Fatalf("esperava bloqueio por idempotência, veio: %v", err)
	}
}

// Função CANC (:23G): inativa a SSI correspondente.
func TestMT671Cancelamento(t *testing.T) {
	s := novoSvc(t)
	nova := ":20C::SEME//REF-N\n:23G:NEWM\n:11A::DEAL//USD\n:22F::MARK//FOEX\n:22F::PREF//PREF\n:95P::SSIR//BARCGB22\n:95P::ACCW//DEUTDEFFXXX"
	if _, err := s.ImportarMT671Texto(nova, "swift"); err != nil {
		t.Fatalf("NEWM: %v", err)
	}
	if lista, _ := s.Consultar("BARCGB22", "USD", "FOEX", "", false, false); len(lista) != 1 {
		t.Fatalf("SSI deveria estar ativa após NEWM")
	}
	canc := ":20C::SEME//REF-C\n:23G:CANC\n:11A::DEAL//USD\n:22F::MARK//FOEX\n:22F::PREF//PREF\n:95P::SSIR//BARCGB22\n:95P::ACCW//DEUTDEFFXXX"
	if _, err := s.ImportarMT671Texto(canc, "swift"); err != nil {
		t.Fatalf("CANC: %v", err)
	}
	if lista, _ := s.Consultar("BARCGB22", "USD", "FOEX", "", false, false); len(lista) != 0 {
		t.Fatalf("SSI deveria sumir da consulta ativa após CANC")
	}
	if lista, _ := s.Consultar("BARCGB22", "USD", "FOEX", "", false, true); len(lista) != 1 || lista[0].Status != model.SSIInativa {
		t.Fatalf("SSI deveria constar como inativa, veio %+v", lista)
	}
}

// A vigência é um dado exposto, não um filtro: uma SSI ativa com vigência futura
// (ou expirada) aparece normalmente na consulta. Os sistemas consumidores é que
// aplicam a data. Só o status (inativa) oculta da consulta padrão.
func TestVigenciaNaoFiltra(t *testing.T) {
	s := novoSvc(t)
	fut := model.SSI{BIC: "DEUTDEFF", Moeda: "EUR", Produtos: []string{"FOEX"}, VigenteDe: "2999-01-01",
		Banqueiro: model.Persona{Tipo: model.Ident95P, BIC: "DEUTDEFFXXX"}}
	id, err := s.SolicitarCriar(fut, "alice")
	if err != nil {
		t.Fatalf("criar: %v", err)
	}
	if err := s.Aprovar(id, "bob"); err != nil {
		t.Fatalf("aprovar: %v", err)
	}
	// Vigência futura NÃO deve esconder a SSI da consulta padrão.
	if lista, _ := s.Consultar("DEUTDEFF", "EUR", "FOEX", "", false, false); len(lista) != 1 {
		t.Fatalf("SSI com vigência futura deveria aparecer na consulta, veio %d", len(lista))
	}
	// A vigência também deve vir no payload (para o consumidor aplicar a regra).
	lista, _ := s.Consultar("DEUTDEFF", "EUR", "FOEX", "", false, false)
	if len(lista) == 1 && lista[0].VigenteDe != "2999-01-01" {
		t.Fatalf("vigente_de deveria ser exposto, veio %q", lista[0].VigenteDe)
	}
}
