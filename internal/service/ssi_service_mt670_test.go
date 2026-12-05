package service

import (
	"strings"
	"testing"

	"ssi/internal/model"
)

// SSI NOSTRO: nasce pendente de MT670; gerar a MT670 limpa a pendência e arquiva
// a mensagem; e uma MT671 externa NUNCA sobrescreve uma SSI NOSTRO (RN-011).
func TestNostroMT670EBloqueioMT671(t *testing.T) {
	s := novoSvc(t)

	// Cadastro manual de uma SSI NOSTRO (passa por maker-checker).
	base := model.SSI{
		BIC: "MYBKBRSP", Moeda: "USD", Produtos: []string{"FOEX"}, Tipo: model.SSINostro,
		Banqueiro: model.Persona{Tipo: model.Ident95P, BIC: "DEUTDEFF", Conta: "999"},
	}
	solic, err := s.SolicitarCriar(base, "alice")
	if err != nil {
		t.Fatalf("solicitar: %v", err)
	}
	if err := s.Aprovar(solic, "bob"); err != nil {
		t.Fatalf("aprovar: %v", err)
	}

	lista, _ := s.Consultar("MYBKBRSP", "USD", "FOEX", "", false, false)
	if len(lista) != 1 {
		t.Fatalf("esperava 1 SSI, veio %d", len(lista))
	}
	nostro := lista[0]
	if nostro.Tipo != model.SSINostro {
		t.Fatalf("tipo esperado NOSTRO, veio %q", nostro.Tipo)
	}
	if !nostro.MT670Pendente {
		t.Fatal("SSI NOSTRO recém-criada deveria estar pendente de MT670")
	}

	// Aparece na fila de pendências MT670.
	pend, _ := s.MT670Pendentes()
	if len(pend) != 1 || pend[0].ID != nostro.ID {
		t.Fatalf("esperava 1 pendência MT670 para a SSI %d, veio %+v", nostro.ID, pend)
	}

	// Gera a MT670 (usuário único + auditoria).
	msg, err := s.GerarMT670(nostro.ID, "carol", "")
	if err != nil {
		t.Fatalf("gerar MT670: %v", err)
	}
	for _, trecho := range []string{
		"{1:F01MYBKBRSPAXXX0000000000}", // bloco 1 (remetente = nós)
		"{2:I670", "N}",                 // bloco 2 (destino serviço SSI)
		":16R:GENL", ":23G:NEWM",
		":16R:DISPAR", ":22H::SSIR//ALLL", ":16S:DISPAR", // distribuir a todos
		":95P::SUBM//MYBKBRSP", ":22F::UDTP//CASH", ":16S:GENL",
		":16R:SSIDET", ":22H::SSIP//NEWS", ":11A::SETT//USD", ":98A::EFFD//",
		":22F::EFFD//OUTS", ":22F::MARK//FOEX",
		":16R:CSHPRTY", ":95P::ACCW//DEUTDEFF", ":16S:CSHPRTY", ":16S:SSIDET",
		"-}", // fim do bloco de texto
	} {
		if !strings.Contains(msg.Conteudo, trecho) {
			t.Fatalf("MT670 gerada não contém %q:\n%s", trecho, msg.Conteudo)
		}
	}
	if msg.Origem != "MT670" {
		t.Fatalf("origem da mensagem esperada MT670, veio %q", msg.Origem)
	}

	// Pendência zerada e mensagem arquivada no cadastro da SSI.
	depois, _ := s.Obter(nostro.ID)
	if depois.MT670Pendente {
		t.Fatal("pendência de MT670 deveria estar zerada após gerar")
	}
	if depois.MT670Em == "" {
		t.Fatal("mt670_em deveria registrar quando a MT670 foi gerada")
	}
	arq, _ := s.MensagemDaSSI(nostro.ID)
	if arq == nil || arq.Origem != "MT670" {
		t.Fatalf("MT670 deveria estar arquivada na SSI, veio %+v", arq)
	}
	if p2, _ := s.MT670Pendentes(); len(p2) != 0 {
		t.Fatalf("fila de pendências MT670 deveria estar vazia, veio %d", len(p2))
	}

	// MT671 externa casando com a chave NOSTRO deve ser BLOQUEADA (item rejeitado).
	intruso := model.SSI{BIC: "MYBKBRSP", Moeda: "USD", Produtos: []string{"FOEX"},
		Banqueiro: model.Persona{Tipo: model.Ident95P, BIC: "CITIUS33", Conta: "666"}}
	out, err := s.ImportarMT671JSON("MT671-INTRUSO", []model.SSI{intruso}, "swift")
	if err != nil {
		t.Fatalf("importar: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("MT671 não deveria aplicar nada sobre uma SSI NOSTRO, aplicou %d", len(out))
	}
	// A NOSTRO continua intacta (banqueiro original, ainda NOSTRO).
	intacta, _ := s.Obter(nostro.ID)
	if intacta.Tipo != model.SSINostro || intacta.Banqueiro.BIC != "DEUTDEFF" {
		t.Fatalf("SSI NOSTRO foi alterada pela MT671: %+v", intacta.Banqueiro)
	}
}

// MT671 recebida grava a SSI como VOSTRO mesmo sem o campo tipo preenchido.
func TestMT671GravaVostro(t *testing.T) {
	s := novoSvc(t)
	_, err := s.ImportarMT671JSON("MT671-V", []model.SSI{{BIC: "BARCGB22", Moeda: "GBP", Produtos: []string{"FOEX"}}}, "swift")
	if err != nil {
		t.Fatalf("importar: %v", err)
	}
	lista, _ := s.Consultar("BARCGB22", "GBP", "FOEX", "", false, false)
	if len(lista) != 1 || lista[0].Tipo != model.SSIVostro {
		t.Fatalf("SSI de MT671 deveria ser VOSTRO, veio %+v", lista)
	}
	if lista[0].MT670Pendente {
		t.Fatal("SSI VOSTRO não deve gerar pendência de MT670")
	}
}
