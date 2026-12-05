// Package mt670 monta mensagens SWIFT MT670 (Standing Settlement Instruction
// Update Notification Request) a partir de uma SSI NOSTRO (nossa instituição).
//
// A MT670 é enviada à SWIFT; ao recebê-la, a SWIFT cria uma MT671 e a encaminha
// a todos os bancos, informando que atualizamos uma de nossas SSIs. Como o
// sistema NÃO está integrado à rede SWIFT, a mensagem é apenas gerada e arquivada
// no cadastro da SSI (igual ao que já se faz com a MT671 recebida).
//
// Gerador PRAGMÁTICO, fiel à estrutura do ISO 15022 / SWIFT (categoria 6). A
// mensagem é uma mensagem FIN completa, com os três blocos:
//
//	{1:F01<terminal>0000000000}   bloco 1 — cabeçalho básico (remetente = nós)
//	{2:I670<destino>N}            bloco 2 — cabeçalho de aplicação (destino = serviço SSI)
//	{4: ... -}                    bloco 4 — texto (conteúdo da notificação)
//
// Bloco 4 (sequências e sub-blocos 16R/16S):
//
//	:16R:GENL
//	:20C::SEME//<ref>             referência da mensagem
//	:23G:NEWM                     função: nova notificação
//	  :16R:DISPAR                 parâmetro de distribuição
//	  :22H::SSIR//ALLL            distribuir a TODOS os usuários SWIFT
//	  :16S:DISPAR
//	:95P::SUBM//<nosso BIC>       parte submissora = nossa instituição
//	:95Q::CONT//<contato>         contato para dúvidas (opcional)
//	:22F::UDTP//CASH              tipo de atualização de SSI (cash)
//	:16S:GENL
//	:16R:SSIDET
//	:22H::SSIP//NEWS              propósito: SSI nova
//	:20C::SSIR//<ref da SSI>      referência da SSI
//	:11A::SETT//<moeda>           moeda (ISO 4217)
//	:98A::EFFD//<AAAAMMDD>        data efetiva (início de vigência)
//	:22F::EFFD//OUTS              indicador da data efetiva (outstanding)
//	:22F::MARK//<produto>         área de mercado (repetível)
//	  :16R:CSHPRTY :95a::<papel>//... [:97A::CASH//<conta>] :16S:CSHPRTY
//	:16S:SSIDET
//	-}
//
// Deve ser refinado contra o guia oficial da SWIFT (categoria 6) da release em
// vigor antes de uso em produção (endereços dos blocos 1/2 são ilustrativos, pois
// o sistema não está conectado à rede FIN).
package mt670

import (
	"fmt"
	"strings"
	"time"

	"ssi/internal/model"
)

// destinoServicoSSI é o endereço de destino (bloco 2) do serviço de SSI da SWIFT,
// que redistribui a notificação via MT671. Ilustrativo (não conectado à FIN).
const destinoServicoSSI = "SWFTXXXX"

// Função da MT670 (campo :23G:) e propósito do SSI (:22H::SSIP):
//   NEWM — nova SSI (SSIP NEWS); CANC — cancelamento (23G CANC); RECO — reconfirmação (SSIP RECO).
func funcao23G(f string) (g23, ssip string) {
	switch strings.ToUpper(strings.TrimSpace(f)) {
	case model.FuncCANC:
		return "CANC", "NEWS"
	case "RECO":
		return "NEWM", "RECO"
	default:
		return "NEWM", "NEWS"
	}
}

// Gerar monta o texto completo de uma MT670 (blocos 1/2/4) a partir de uma SSI
// NOSTRO, com a função dada (NEWM/CANC/RECO), e devolve (texto, referência).
func Gerar(s model.SSI, funcao string) (texto, ref string) {
	ref = referencia(s)
	g23, ssip := funcao23G(funcao)

	// Bloco 4 — texto.
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }

	// Sequência A — General Information.
	w(":16R:GENL")
	w(":20C::SEME//%s", ref)
	w(":23G:%s", g23)
	// A2 — Distribution Parameter (dentro de GENL): distribuir a todos os bancos.
	w(":16R:DISPAR")
	w(":22H::SSIR//ALLL")
	w(":16S:DISPAR")
	if s.BIC != "" {
		w(":95P::SUBM//%s", s.BIC) // parte submissora = nossa instituição (NOSTRO)
	}
	if ct, ok := primeiroContato(s); ok {
		contato(w, ct)
	}
	w(":22F::UDTP//CASH") // tipo de atualização de SSI
	w(":16S:GENL")

	// Sequência B — Standing Settlement Instruction Details.
	w(":16R:SSIDET")
	w(":22H::SSIP//%s", ssip) // propósito: NEWS (nova) | RECO (reconfirmação)
	w(":20C::SSIR//SSI-%d", s.ID)
	if s.Moeda != "" {
		w(":11A::SETT//%s", s.Moeda)
	}
	w(":98A::EFFD//%s", dataMT(s.VigenteDe))
	w(":22F::EFFD//OUTS") // indicador: efetiva p/ trades liquidando a partir da data
	for _, p := range s.Produtos {
		w(":22F::MARK//%s", p)
	}

	// Cadeia de liquidação: intermediário(s) -> banqueiro -> beneficiário.
	for _, it := range s.Intermediarios {
		papel := "EREG" // 1º intermediário
		if it.Ordem == 2 {
			papel = "ERFE" // 2º intermediário
		}
		bloco(w, papel, it.Persona)
	}
	if !s.Banqueiro.Vazia() {
		bloco(w, "ACCW", s.Banqueiro)
	}
	if !s.Beneficiario.Vazia() {
		bloco(w, "BENM", s.Beneficiario)
	}
	w(":16S:SSIDET")

	corpo := b.String()
	ltRemetente := enderecoLT(s.BIC)
	bloco1 := fmt.Sprintf("{1:F01%s0000000000}", ltRemetente)
	bloco2 := fmt.Sprintf("{2:I670%sN}", destinoServicoSSI)
	bloco4 := "{4:\n" + corpo + "-}"
	return bloco1 + bloco2 + "\n" + bloco4 + "\n", ref
}

// Validar confere o domínio dos campos antes de emitir a MT670 ao mercado
// (evita distribuir uma mensagem com moeda/área de mercado inválida).
func Validar(s model.SSI) error {
	if s.BIC == "" {
		return model.ErrCampo("SSI sem BIC — não é possível gerar MT670")
	}
	if !model.MoedaValida(s.Moeda) {
		return model.ErrCampo("moeda inválida para MT670: " + s.Moeda)
	}
	if err := model.ValidarProdutos(s.Produtos); err != nil {
		return err
	}
	if s.Banqueiro.Vazia() && len(s.Intermediarios) == 0 {
		return model.ErrCampo("SSI sem cadeia de liquidação (banqueiro/intermediário) para a MT670")
	}
	return nil
}

// bloco escreve um sub-bloco CSHPRTY (:95a + :97A opcional) para uma persona.
func bloco(w func(string, ...any), papel string, p model.Persona) {
	w(":16R:CSHPRTY")
	switch p.Tipo {
	case model.Ident95Q:
		linhas := p.Nome
		if len(linhas) == 0 {
			linhas = []string{""}
		}
		w(":95Q::%s//%s", papel, linhas[0])
		for _, l := range linhas[1:] {
			w("%s", l) // continuação de nome/endereço
		}
	case model.Ident95R:
		w(":95R::%s/%s/%s", papel, p.Esquema, p.Codigo)
	default: // 95P (BIC)
		w(":95P::%s//%s", papel, p.BIC)
	}
	if p.Conta != "" {
		w(":97A::CASH//%s", p.Conta)
	}
	w(":16S:CSHPRTY")
}

// primeiroContato devolve o primeiro contato preenchido na cadeia (banqueiro,
// beneficiário, intermediários) — vira o :95Q::CONT (contato para dúvidas) da GENL.
func primeiroContato(s model.SSI) (model.Contato, bool) {
	cands := []model.Contato{s.Banqueiro.Contato, s.Beneficiario.Contato}
	for _, it := range s.Intermediarios {
		cands = append(cands, it.Contato)
	}
	for _, c := range cands {
		if !c.Vazio() {
			return c, true
		}
	}
	return model.Contato{}, false
}

// contato escreve o campo :95Q::CONT (contato para dúvidas): pessoa (ou área) na
// linha principal e os demais dados em linhas rotuladas de continuação.
func contato(w func(string, ...any), c model.Contato) {
	principal := c.Pessoa
	if principal == "" {
		principal = c.Area
	}
	w(":95Q::CONT//%s", principal)
	if c.Pessoa != "" && c.Area != "" {
		w("AREA:%s", c.Area)
	}
	if c.Email != "" {
		w("EMAIL:%s", c.Email)
	}
	if c.Telefone != "" {
		w("TEL:%s", c.Telefone)
	}
}

// enderecoLT monta o endereço lógico de terminal (12 caracteres) do bloco 1 a
// partir do BIC: BIC(8) + código de terminal + filial (3). Ex.: MYBKBRSP -> MYBKBRSPAXXX.
func enderecoLT(bic string) string {
	b := strings.ToUpper(strings.TrimSpace(bic))
	switch {
	case len(b) >= 11:
		return b[:8] + "A" + b[8:11]
	case len(b) == 8:
		return b + "AXXX"
	case b == "":
		return "XXXXXXXXAXXX"
	default:
		return (b + "AXXXXXXXXXXX")[:12]
	}
}

// referencia monta uma referência única da mensagem (:20C::SEME).
func referencia(s model.SSI) string {
	return fmt.Sprintf("MT670-%d-%s", s.ID, time.Now().UTC().Format("20060102150405"))
}

// dataMT converte AAAA-MM-DD -> AAAAMMDD; vazio -> data de hoje (UTC).
func dataMT(d string) string {
	d = strings.TrimSpace(d)
	if d == "" {
		return time.Now().UTC().Format("20060102")
	}
	return strings.ReplaceAll(d, "-", "")
}
