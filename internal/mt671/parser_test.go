package mt671

import "testing"

const exemplo = `:20C::SEME//MT671-TEST
:23G:NEWM
:11A::DEAL//USD
:98A::EFFD//20261203
:22F::MARK//FOEX
:22F::MARK//SECU
:22F::PREF//ALT1
:95P::SSIR//CHASUS33
:95P::ACCW//DEUTDEFFXXX
:97A::CASH//12345
:95Q::CONT//AREA:Mesa FX
PESSOA:John Doe
EMAIL:fx@deutsche.com
TEL:+49 69 555 0100
:95Q::EREG//BANK OF EXAMPLE
123 WALL ST
:95R::ERFE/USABA/021000021
:95P::BENM//BARCGB22`

func TestParseMT671Exemplo(t *testing.T) {
	res, err := Parse(exemplo)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.RefMensagem != "MT671-TEST" || len(res.SSIs) != 1 {
		t.Fatalf("cabeçalho/ssi: %+v", res)
	}
	s := res.SSIs[0]
	if s.BIC != "CHASUS33" {
		t.Fatalf("contraparte (BIC): %q", s.BIC)
	}
	if s.Moeda != "USD" {
		t.Fatalf("moeda: %q", s.Moeda)
	}
	if len(s.Produtos) != 2 || s.Produtos[0] != "FOEX" || s.Produtos[1] != "SECU" {
		t.Fatalf("produtos: %+v", s.Produtos)
	}
	if s.Preferencia != "ALT1" {
		t.Fatalf("preferência: %q", s.Preferencia)
	}
	if s.VigenteDe != "2026-12-03" {
		t.Fatalf("vigência: %q", s.VigenteDe)
	}
	if s.Banqueiro.Tipo != "95P" || s.Banqueiro.BIC != "DEUTDEFFXXX" || s.Banqueiro.Conta != "12345" {
		t.Fatalf("banqueiro: %+v", s.Banqueiro)
	}
	if c := s.Banqueiro.Contato; c.Area != "Mesa FX" || c.Pessoa != "John Doe" || c.Email != "fx@deutsche.com" || c.Telefone != "+49 69 555 0100" {
		t.Fatalf("contato do banqueiro: %+v", s.Banqueiro.Contato)
	}
	if len(s.Intermediarios) != 2 {
		t.Fatalf("intermediários: %+v", s.Intermediarios)
	}
	if s.Intermediarios[0].Tipo != "95Q" || len(s.Intermediarios[0].Nome) != 2 {
		t.Fatalf("interm1 (95Q nome): %+v", s.Intermediarios[0])
	}
	if s.Intermediarios[1].Tipo != "95R" || s.Intermediarios[1].Esquema != "USABA" || s.Intermediarios[1].Codigo != "021000021" {
		t.Fatalf("interm2 (95R ABA): %+v", s.Intermediarios[1])
	}
	if s.Beneficiario.Tipo != "95P" || s.Beneficiario.BIC != "BARCGB22" {
		t.Fatalf("beneficiário: %+v", s.Beneficiario)
	}
}
