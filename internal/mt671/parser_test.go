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

// MT671 completa: todas as sequências/subsequências e variações de campo.
//   - GENL: SEME, 23G com subfunção, A1 LINK (PREV+RELA), SUBM, CONT, UDTP, SAFE
//   - SSIDET 1: SSIP//RECO, SSIR, SETT, 98C (data+hora) EFFD, 22F EFFD indicador,
//     dois MARK; dois CSHPRTY — ACCW (95P, com conta) e BENM (95Q) — provando que a
//     conta liga à parte do PRÓPRIO bloco; B2 OTHRDET com 70E e 22F PMTH.
//   - SSIDET 2: INT1 (95R) + INT2 (95S, ID alternativo) + BENM; sem conta no 2º.
//   - Sequência C: 70E narrativa geral.
const exemploCompleto = `{1:F01SWFTXXXXAXXX0000000000}{2:I671MYBKBRSPN}
{4:
:16R:GENL
:20C::SEME//FULL-001
:23G:AMND/CODU
:16R:LINK
:20C::PREV//PREVREF-9
:16S:LINK
:16R:LINK
:20C::RELA//RELREF-7
:16S:LINK
:95P::SUBM//BARCGB22
:95Q::CONT//AREA:Mesa Caixa
PESSOA:Ada Lovelace
EMAIL:ssi@barclays.com
TEL:+44 20 7000 0000
:22F::UDTP//CASH
:97A::SAFE//SAFE-777
:16S:GENL
:16R:SSIDET
:22H::SSIP//RECO
:20C::SSIR//CP-REF-1
:11A::SETT//EUR
:98C::EFFD//20261231235959
:22F::EFFD//OUTS
:22F::MARK//FOEX
:22F::MARK//MMKT
:16R:CSHPRTY
:95P::ACCW//DEUTDEFF
:97A::CASH//ACCT-ONE
:16S:CSHPRTY
:16R:CSHPRTY
:95Q::BENM//FUNDO ALFA
RUA 1, 100
:97A::CASH//BENE-ACCT
:16S:CSHPRTY
:16R:OTHRDET
:70E::ADTX//PRIORIDADE ALTA
CONFIRMAR POR TELEFONE
:22F::PMTH//COVE
:16S:OTHRDET
:16S:SSIDET
:16R:SSIDET
:22H::SSIP//NEWS
:11A::SETT//USD
:98A::EFFD//20270115
:22F::MARK//SECU
:16R:CSHPRTY
:95R::INT1/USABA/021000021
:16S:CSHPRTY
:16R:CSHPRTY
:95S::INT2/DRLC/US/DRV-42
:16S:CSHPRTY
:16R:CSHPRTY
:95P::BENM//CHASUS33
:16S:CSHPRTY
:16S:SSIDET
:16R:OTHRDET
:70E::ADTX//MENSAGEM GERAL DA SEQUENCIA C
:16S:OTHRDET
-}`

func TestParseMT671Completo(t *testing.T) {
	res, err := Parse(exemploCompleto)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// Cabeçalho / GENL.
	if res.RefMensagem != "FULL-001" || res.Funcao != "AMND" || res.Subfuncao != "CODU" {
		t.Fatalf("cabeçalho: %+v", res)
	}
	if res.Remetente != "SWFTXXXX" {
		t.Fatalf("remetente (bloco 1): %q", res.Remetente)
	}
	if res.Submetente != "BARCGB22" || res.TipoAtualizacao != "CASH" || res.ContaSafe != "SAFE-777" {
		t.Fatalf("GENL: subm=%q udtp=%q safe=%q", res.Submetente, res.TipoAtualizacao, res.ContaSafe)
	}
	if res.ContatoSubmetente == nil || res.ContatoSubmetente.Pessoa != "Ada Lovelace" || res.ContatoSubmetente.Email != "ssi@barclays.com" {
		t.Fatalf("contato submetente: %+v", res.ContatoSubmetente)
	}
	// A1 LINK (PREV + RELA).
	if len(res.Linkagens) != 2 || res.Linkagens[0].Tipo != "PREV" || res.Linkagens[0].Referencia != "PREVREF-9" ||
		res.Linkagens[1].Tipo != "RELA" || res.Linkagens[1].Referencia != "RELREF-7" {
		t.Fatalf("linkagens: %+v", res.Linkagens)
	}
	if len(res.SSIs) != 2 || len(res.Detalhes) != 2 {
		t.Fatalf("esperava 2 SSIs e 2 detalhes, veio %d/%d", len(res.SSIs), len(res.Detalhes))
	}

	// SSI 1.
	s0, d0 := res.SSIs[0], res.Detalhes[0]
	if s0.BIC != "BARCGB22" || s0.Moeda != "EUR" {
		t.Fatalf("SSI1 chave: %+v", s0)
	}
	if s0.VigenteDe != "2026-12-31" { // 98C: data extraída de AAAAMMDDHHMMSS
		t.Fatalf("SSI1 vigência (98C): %q", s0.VigenteDe)
	}
	if len(s0.Produtos) != 2 || s0.Produtos[0] != "FOEX" || s0.Produtos[1] != "MMKT" {
		t.Fatalf("SSI1 produtos: %+v", s0.Produtos)
	}
	if d0.Proposito != "RECO" || d0.RefSSI != "CP-REF-1" || d0.IndicadorEFFD != "OUTS" || d0.MetodoPagto != "COVE" {
		t.Fatalf("SSI1 detalhe: %+v", d0)
	}
	// Conta liga à parte do próprio bloco CSHPRTY.
	if s0.Banqueiro.BIC != "DEUTDEFF" || s0.Banqueiro.Conta != "ACCT-ONE" {
		t.Fatalf("SSI1 banqueiro: %+v", s0.Banqueiro)
	}
	if s0.Beneficiario.Tipo != "95Q" || len(s0.Beneficiario.Nome) != 2 || s0.Beneficiario.Conta != "BENE-ACCT" {
		t.Fatalf("SSI1 beneficiário (conta do bloco certo): %+v", s0.Beneficiario)
	}
	if s0.Instrucoes != "PRIORIDADE ALTA\nCONFIRMAR POR TELEFONE" {
		t.Fatalf("SSI1 instruções (70E B2): %q", s0.Instrucoes)
	}

	// SSI 2: INT1 (95R), INT2 (95S), BENM; narrativa geral (seq C) preenche instruções.
	s1, d1 := res.SSIs[1], res.Detalhes[1]
	if s1.Moeda != "USD" || d1.Proposito != "NEWS" || s1.VigenteDe != "2027-01-15" {
		t.Fatalf("SSI2: %+v / %+v", s1, d1)
	}
	if len(s1.Intermediarios) != 2 {
		t.Fatalf("SSI2 intermediários: %+v", s1.Intermediarios)
	}
	if s1.Intermediarios[0].Tipo != "95R" || s1.Intermediarios[0].Esquema != "USABA" || s1.Intermediarios[0].Codigo != "021000021" {
		t.Fatalf("SSI2 int1 (95R): %+v", s1.Intermediarios[0])
	}
	if s1.Intermediarios[1].Tipo != "95S" || s1.Intermediarios[1].TipoID != "DRLC" || s1.Intermediarios[1].Pais != "US" || s1.Intermediarios[1].Codigo != "DRV-42" {
		t.Fatalf("SSI2 int2 (95S): %+v", s1.Intermediarios[1])
	}
	if s1.Beneficiario.BIC != "CHASUS33" {
		t.Fatalf("SSI2 beneficiário: %+v", s1.Beneficiario)
	}
	if s1.Instrucoes != "MENSAGEM GERAL DA SEQUENCIA C" {
		t.Fatalf("SSI2 instruções (70E seq C): %q", s1.Instrucoes)
	}
}
