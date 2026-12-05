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

// Formato ENQUADRADO: envelope FIN {1}{2}{4-}, GENL com SUBM (contraparte) e
// DISPAR com SSIR (destinatário, deve ser ignorado), e dois blocos SSIDET.
const exemploEnquadrado = `{1:F01BANKBRSPAXXX0000000000}{2:I671SWFTXXXXN}
{4:
:16R:GENL
:20C::SEME//MSG-2SSI
:23G:NEWM
:16R:DISPAR
:95P::SSIR//MYBKBRSP
:16S:DISPAR
:95P::SUBM//BARCGB22
:22F::UDTP//CASH
:16S:GENL
:16R:SSIDET
:22H::SSIP//NEWS
:11A::SETT//GBP
:98A::EFFD//20261210
:22F::MARK//FOEX
:16R:CSHPRTY
:95P::ACCW//DEUTDEFF
:97A::CASH//111
:16S:CSHPRTY
:16S:SSIDET
:16R:SSIDET
:22H::SSIP//NEWS
:11A::SETT//USD
:22F::MARK//SECU
:16R:CSHPRTY
:95P::ACCW//CHASUS33
:16S:CSHPRTY
:16S:SSIDET
-}`

func TestParseMT671Enquadrado(t *testing.T) {
	res, err := Parse(exemploEnquadrado)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.RefMensagem != "MSG-2SSI" || res.Funcao != "NEWM" {
		t.Fatalf("cabeçalho: %+v", res)
	}
	if len(res.SSIs) != 2 {
		t.Fatalf("esperava 2 SSIs (2 SSIDET), veio %d", len(res.SSIs))
	}
	// Contraparte = SUBM (não o SSIR destinatário).
	for i, s := range res.SSIs {
		if s.BIC != "BARCGB22" {
			t.Fatalf("SSI %d: contraparte deveria ser BARCGB22 (SUBM), veio %q", i, s.BIC)
		}
	}
	if res.SSIs[0].Moeda != "GBP" || res.SSIs[0].Produtos[0] != "FOEX" || res.SSIs[0].Banqueiro.BIC != "DEUTDEFF" || res.SSIs[0].Banqueiro.Conta != "111" {
		t.Fatalf("SSI 1: %+v / banq %+v", res.SSIs[0], res.SSIs[0].Banqueiro)
	}
	if res.SSIs[1].Moeda != "USD" || res.SSIs[1].Produtos[0] != "SECU" || res.SSIs[1].Banqueiro.BIC != "CHASUS33" {
		t.Fatalf("SSI 2: %+v / banq %+v", res.SSIs[1], res.SSIs[1].Banqueiro)
	}
}
