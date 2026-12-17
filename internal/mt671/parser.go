// Package mt671 traduz mensagens SWIFT MT671 (Standing Settlement Instruction
// Update Notification) nas SSIs que elas carregam.
//
// A MT671 é enviada pela SWIFT como resultado de uma MT670. Estrutura ISO 15022
// (SWIFT Category 6 — Message Reference Guide) tratada por este parser:
//
//	Sequência A — GENL (geral, obrigatória, não repetitiva)
//	  :16R:GENL
//	  :20C::SEME//      referência da mensagem (M)
//	  :23G:FUNC[/SUB]   função (NEWM/CANC/AMND/REPL) + subfunção (DUPL/COPY/CODU) (M)
//	  Subsequência A1 — LINK (ligações, opcional, repetitiva)
//	    :16R:LINK  :20C::PREV//|::RELA//  :16S:LINK
//	  :95a::SUBM//      parte submissora = contraparte dona das SSIs (M)
//	  :95a::CONT//      contato (opcional)
//	  :22F::UDTP//      tipo de atualização: CASH|SECU (M)
//	  :97A::SAFE//      conta de custódia (opcional)
//	  :16S:GENL
//	Sequência B — SSIDET (detalhe da SSI, obrigatória, repetitiva — 1 SSI por bloco)
//	  :16R:SSIDET
//	  :22H::SSIP//      propósito: NEWS (nova) | RECO (reconfirmação) (M)
//	  :20C::SSIR//      referência da SSI na contraparte (opcional)
//	  :11A::SETT//      moeda de liquidação (ISO 4217) (M)
//	  :98A|98C::EFFD//  data de vigência (M)
//	  :22F::EFFD//      indicador de vigência: FUTU/OUTS/RCON/SETT/TRAD (opcional)
//	  :22F::MARK//      área de mercado/produto: ANYY/FOEX/SECU/... (repetível)
//	  Subsequência B1 — CSHPRTY (partes de caixa, obrigatória, repetitiva)
//	    :16R:CSHPRTY
//	    :95a::ACCW//|::INT1//|::INT2//|::BENM//|::ALTE//   parte (P/Q/R/S)
//	    :97A::CASH//    conta de caixa DA PARTE deste bloco (opcional)
//	    :16S:CSHPRTY
//	  Subsequência B2 — OTHRDET (outros detalhes, opcional)
//	    :16R:OTHRDET  :70E::ADTX//narrativa  :22F::PMTH//COVE  :16S:OTHRDET
//	  :16S:SSIDET
//	Sequência C — OTHRDET (outros detalhes gerais, opcional): :70E::ADTX// etc.
//
// Também aceita o formato PLANO (1ª versão): campos :TAG: soltos, uma única SSI,
// sem blocos 16R/16S — mantido por retrocompatibilidade.
package mt671

import (
	"strings"

	"ssi/internal/model"
)

// ErrNaoImplementado mantido por compatibilidade (não é mais retornado).
var ErrNaoImplementado = model.ErrCampo("parser de MT671 ainda não implementado")

// Linkagem é uma referência da subsequência A1 (LINK) a outra mensagem.
type Linkagem struct {
	Tipo       string `json:"tipo"`       // PREV (anterior) | RELA (relacionada)
	Referencia string `json:"referencia"` // :20C//
}

// DetalheSSI carrega os campos de conformidade de uma SSIDET que não têm lugar
// no modelo de domínio (SSI), para o preview e a auditoria não perderem nada.
type DetalheSSI struct {
	RefSSI        string `json:"ref_ssi,omitempty"`          // :20C::SSIR
	Proposito     string `json:"proposito,omitempty"`        // :22H::SSIP — NEWS | RECO
	IndicadorEFFD string `json:"indicador_effd,omitempty"`   // :22F::EFFD — FUTU/OUTS/...
	MetodoPagto   string `json:"metodo_pagamento,omitempty"` // :22F::PMTH — COVE
}

// Resultado é o conteúdo traduzido de uma MT671.
type Resultado struct {
	RefMensagem       string         `json:"ref_mensagem"`                 // :20C::SEME
	Funcao            string         `json:"funcao"`                       // :23G: NEWM|CANC|AMND|REPL
	Subfuncao         string         `json:"subfuncao,omitempty"`          // :23G: DUPL|COPY|CODU
	Remetente         string         `json:"remetente,omitempty"`          // BIC do bloco 1 (envelope)
	Submetente        string         `json:"submetente,omitempty"`         // :95a::SUBM (BIC ou nome)
	ContatoSubmetente *model.Contato `json:"contato_submetente,omitempty"` // :95a::CONT
	TipoAtualizacao   string         `json:"tipo_atualizacao,omitempty"`   // :22F::UDTP — CASH|SECU
	ContaSafe         string         `json:"conta_safe,omitempty"`         // :97A::SAFE (GENL)
	Narrativa         string         `json:"narrativa,omitempty"`          // :70E::ADTX da sequência C
	MetodoPagto       string         `json:"metodo_pagamento,omitempty"`   // :22F::PMTH da sequência C
	Linkagens         []Linkagem     `json:"linkagens,omitempty"`          // subsequência A1 (LINK)
	SSIs              []model.SSI    `json:"ssis"`
	Detalhes          []DetalheSSI   `json:"detalhes,omitempty"` // alinhado por índice com SSIs
}

type campo struct {
	tag    string
	qual   string
	dss    string
	valor  string
	linhas []string
}

// montagem acumula uma SSIDET em construção (SSI + personas por papel + detalhe).
type montagem struct {
	ssi      model.SSI
	personas map[string]*model.Persona
	detalhe  DetalheSSI
}

// Parse recebe o texto cru de uma MT671 e devolve as SSIs contidas, além dos
// metadados de conformidade. Reconhece o formato ENQUADRADO (envelope FIN + blocos
// 16R/16S) e, por retrocompatibilidade, o formato PLANO (campos soltos, 1 SSI).
func Parse(texto string) (Resultado, error) {
	if strings.TrimSpace(texto) == "" {
		return Resultado{}, model.ErrCampo("mensagem MT671 vazia")
	}
	campos := tokenize(extrairBloco4(texto))
	res := Resultado{Remetente: extrairRemetente(texto)}

	temBloco := false
	for _, c := range campos {
		if c.tag == "16R" {
			temBloco = true
			break
		}
	}

	if !temBloco {
		for _, c := range campos {
			if c.tag == "20C" && c.qual == "SEME" {
				res.RefMensagem = c.valor
			}
			if c.tag == "23G" {
				res.Funcao = strings.ToUpper(c.qual)
				res.Subfuncao = strings.ToUpper(c.dss)
			}
		}
		ssi := construir(campos, res.RefMensagem)
		if ssi.BIC == "" && ssi.Moeda == "" && len(ssi.Produtos) == 0 {
			return Resultado{}, model.ErrCampo("não reconheci campos de SSI na mensagem (confira o formato :TAG:)")
		}
		res.SSIs = []model.SSI{ssi}
		res.Detalhes = []DetalheSSI{{}}
		return res, nil
	}

	return parseEnquadrado(campos, res)
}

// parseEnquadrado percorre os blocos 16R/16S mantendo o contexto (sequência e
// subsequência atuais), de modo que cada campo seja atribuído à parte certa —
// em especial a conta :97A à parte :95a do MESMO bloco CSHPRTY.
func parseEnquadrado(campos []campo, res Resultado) (Resultado, error) {
	var submBIC, submNome string
	var cur *montagem        // SSIDET em montagem (nil = fora de SSIDET)
	var party *model.Persona // CSHPRTY em montagem
	var role string          // papel da parte do CSHPRTY atual
	ctx := ""                // "", "LINK", "CSHPRTY", "OTHRDET"

	finalizeParty := func() {
		if cur != nil && party != nil && role != "" && !party.Vazia() {
			p := *party
			cur.personas[role] = &p
		}
		party = nil
		role = ""
	}
	finalizeSSI := func() {
		if cur == nil {
			return
		}
		montarPersonas(&cur.ssi, cur.personas)
		res.SSIs = append(res.SSIs, cur.ssi)
		res.Detalhes = append(res.Detalhes, cur.detalhe)
		cur = nil
	}

	for _, c := range campos {
		if c.tag == "16R" {
			switch c.qual {
			case "LINK":
				ctx = "LINK"
			case "CSHPRTY":
				ctx, party, role = "CSHPRTY", &model.Persona{}, ""
			case "OTHRDET":
				ctx = "OTHRDET"
			case "SSIDET":
				cur = &montagem{
					ssi:      model.SSI{RefMensagem: res.RefMensagem, Origem: model.OrigemMT671},
					personas: map[string]*model.Persona{},
				}
				ctx = ""
			default: // GENL, DISPAR (DISPAR só existe na MT670; ignorado aqui)
				ctx = ""
			}
			continue
		}
		if c.tag == "16S" {
			switch c.qual {
			case "CSHPRTY":
				finalizeParty()
				ctx = ""
			case "SSIDET":
				finalizeSSI()
				ctx = ""
			default: // LINK, OTHRDET, GENL, DISPAR
				ctx = ""
			}
			continue
		}

		switch {
		case ctx == "LINK":
			if c.tag == "20C" && (c.qual == "PREV" || c.qual == "RELA") {
				res.Linkagens = append(res.Linkagens, Linkagem{Tipo: c.qual, Referencia: c.valor})
			}

		case ctx == "CSHPRTY":
			switch c.tag {
			case "95P", "95Q", "95R", "95S":
				if r := papelDe[c.qual]; r != "" {
					role = r
					*party = personaDe(c)
				}
			case "97A": // :97A::CASH// — conta da parte DESTE bloco
				if party != nil {
					party.Conta = c.valor
				}
			}

		case ctx == "OTHRDET":
			if cur != nil { // B2 — detalhes desta SSI
				switch c.tag {
				case "70E":
					cur.ssi.Instrucoes = juntarNarrativa(cur.ssi.Instrucoes, c.linhas)
				case "22F":
					if c.qual == "PMTH" {
						cur.detalhe.MetodoPagto = strings.ToUpper(c.valor)
					}
				}
			} else { // Sequência C — detalhes gerais da mensagem
				switch c.tag {
				case "70E":
					res.Narrativa = juntarNarrativa(res.Narrativa, c.linhas)
				case "22F":
					if c.qual == "PMTH" {
						res.MetodoPagto = strings.ToUpper(c.valor)
					}
				}
			}

		case cur == nil: // Sequência A (GENL)
			switch c.tag {
			case "20C":
				if c.qual == "SEME" {
					res.RefMensagem = c.valor
				}
			case "23G":
				res.Funcao = strings.ToUpper(c.qual)
				res.Subfuncao = strings.ToUpper(c.dss)
			case "95P", "95Q", "95R", "95S":
				switch c.qual {
				case "SUBM":
					p := personaDe(c)
					if p.Tipo == model.Ident95P {
						submBIC = p.BIC
					} else {
						submNome = strings.Join(p.Nome, " / ")
					}
					res.Submetente = ou(submBIC, submNome)
				case "CONT":
					ct := parseContato(c.linhas)
					res.ContatoSubmetente = &ct
				}
			case "22F":
				if c.qual == "UDTP" {
					res.TipoAtualizacao = strings.ToUpper(c.valor)
				}
			case "97A":
				if c.qual == "SAFE" {
					res.ContaSafe = c.valor
				}
			}

		default: // dentro de SSIDET (fora de sub-bloco)
			switch c.tag {
			case "22H":
				if c.qual == "SSIP" {
					cur.detalhe.Proposito = strings.ToUpper(c.valor)
				}
			case "20C":
				if c.qual == "SSIR" {
					cur.detalhe.RefSSI = c.valor
				}
			case "11A":
				if c.qual == "SETT" && cur.ssi.Moeda == "" {
					cur.ssi.Moeda = strings.ToUpper(c.valor)
				}
			case "98A", "98C", "98E":
				if c.qual == "EFFD" && cur.ssi.VigenteDe == "" {
					cur.ssi.VigenteDe = formatarData(c.valor)
				}
			case "22F":
				switch c.qual {
				case "MARK", "FRNR":
					if c.valor != "" {
						cur.ssi.Produtos = append(cur.ssi.Produtos, strings.ToUpper(c.valor))
					}
				case "EFFD":
					cur.detalhe.IndicadorEFFD = strings.ToUpper(c.valor)
				case "PREF": // proprietário (fora do padrão MT671): slot da chave forte
					cur.ssi.Preferencia = strings.ToUpper(c.valor)
				}
			}
		}
	}
	finalizeParty()
	finalizeSSI()

	// A contraparte (dona das SSIs) é a parte submissora (:95a::SUBM) da GENL.
	for i := range res.SSIs {
		if res.SSIs[i].BIC == "" {
			res.SSIs[i].BIC = submBIC
		}
		// Narrativa geral (sequência C) preenche instruções vazias.
		if res.SSIs[i].Instrucoes == "" && res.Narrativa != "" {
			res.SSIs[i].Instrucoes = res.Narrativa
		}
	}

	if len(res.SSIs) == 0 {
		return Resultado{}, model.ErrCampo("nenhum bloco SSIDET com conteúdo de SSI reconhecido")
	}
	return res, nil
}

// montarPersonas transfere o mapa de personas (por papel) para os campos da SSI.
func montarPersonas(ssi *model.SSI, personas map[string]*model.Persona) {
	if p := personas["banq"]; p != nil {
		ssi.Banqueiro = *p
	}
	if p := personas["benef"]; p != nil {
		ssi.Beneficiario = *p
	}
	if p := personas["int1"]; p != nil {
		ssi.Intermediarios = append(ssi.Intermediarios, model.Intermediario{Ordem: 1, Persona: *p})
	}
	if p := personas["int2"]; p != nil {
		ssi.Intermediarios = append(ssi.Intermediarios, model.Intermediario{Ordem: 2, Persona: *p})
	}
}

// juntarNarrativa concatena linhas de :70E a uma narrativa já existente.
func juntarNarrativa(atual string, linhas []string) string {
	txt := strings.TrimSpace(strings.Join(linhas, "\n"))
	if txt == "" {
		return atual
	}
	if atual == "" {
		return txt
	}
	return atual + "\n" + txt
}

// extrairBloco4 devolve o conteúdo do bloco de texto {4: ... -} de uma mensagem
// FIN; se não houver envelope, devolve o texto como está.
func extrairBloco4(texto string) string {
	i := strings.Index(texto, "{4:")
	if i < 0 {
		return texto
	}
	corpo := texto[i+3:]
	if j := strings.LastIndex(corpo, "-}"); j >= 0 {
		corpo = corpo[:j]
	}
	return corpo
}

// extrairRemetente lê o BIC do remetente do bloco 1 de uma mensagem FIN
// ({1:F01<BIC8><terminal><filial>...}); "" se não houver envelope.
func extrairRemetente(texto string) string {
	i := strings.Index(texto, "{1:")
	if i < 0 {
		return ""
	}
	resto := texto[i+3:]
	j := strings.Index(resto, "}")
	if j < 0 {
		return ""
	}
	conteudo := strings.TrimSpace(resto[:j]) // ex.: F01PEFIGB22AXXX0000000000
	conteudo = strings.TrimPrefix(conteudo, "F01")
	conteudo = strings.TrimPrefix(conteudo, "A01") // GPA/FIN alternativos
	if len(conteudo) >= 8 {
		return strings.ToUpper(conteudo[:8])
	}
	return ""
}

func tokenize(texto string) []campo {
	var campos []campo
	for _, raw := range strings.Split(texto, "\n") {
		linha := strings.TrimRight(raw, "\r")
		t := strings.TrimSpace(linha)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, ":") {
			rest := t[1:]
			idx := strings.Index(rest, ":")
			if idx < 0 {
				continue
			}
			c := campo{tag: strings.TrimSpace(rest[:idx])}
			parseConteudo(&c, rest[idx+1:])
			campos = append(campos, c)
		} else if len(campos) > 0 {
			// continuação (ex.: linhas extras de nome/endereço do 95Q ou do 70E)
			campos[len(campos)-1].linhas = append(campos[len(campos)-1].linhas, t)
		}
	}
	return campos
}

func parseConteudo(c *campo, conteudo string) {
	conteudo = strings.TrimPrefix(strings.TrimSpace(conteudo), ":")
	if i := strings.Index(conteudo, "//"); i >= 0 {
		esq := conteudo[:i]
		c.valor = strings.TrimSpace(conteudo[i+2:])
		partes := strings.SplitN(esq, "/", 2)
		c.qual = strings.TrimSpace(partes[0])
		if len(partes) == 2 {
			c.dss = strings.TrimSpace(partes[1])
		}
		if c.valor != "" {
			c.linhas = append(c.linhas, c.valor)
		}
	} else {
		// formato com '/' sem '//' (ex.: 95R/95S -> QUAL/DSS/CODE...)
		partes := strings.Split(conteudo, "/")
		if len(partes) > 0 {
			c.qual = strings.TrimSpace(partes[0])
		}
		if len(partes) > 1 {
			c.dss = strings.TrimSpace(partes[1])
		}
		if len(partes) > 2 {
			c.valor = strings.TrimSpace(strings.Join(partes[2:], "/"))
		}
	}
}

// papelDe mapeia o qualificador da parte (:95a em CSHPRTY) para o papel na cadeia
// de liquidação. Inclui os aliases legados (EREG/ERFE/AUTA) por compatibilidade.
var papelDe = map[string]string{
	"ACCW": "banq",
	"INT1": "int1", "EREG": "int1",
	"INT2": "int2", "ERFE": "int2",
	"BENM": "benef", "AUTA": "benef",
	// ALTE (ID alternativo, :95S) não é um elo da cadeia: não ocupa slot.
}

// construir monta uma SSI a partir de campos PLANOS (formato da 1ª versão, sem
// blocos 16R/16S). A conta :97A liga-se à última persona lida (ultimoPapel).
func construir(campos []campo, ref string) model.SSI {
	ssi := model.SSI{RefMensagem: ref, Origem: model.OrigemMT671}
	personas := map[string]*model.Persona{}
	get := func(papel string) *model.Persona {
		if personas[papel] == nil {
			personas[papel] = &model.Persona{}
		}
		return personas[papel]
	}
	ultimoPapel := "" // persona mais recente, p/ associar contato (:95a CONT) e conta (:97A)
	for _, c := range campos {
		switch c.tag {
		case "11A":
			if ssi.Moeda == "" {
				ssi.Moeda = strings.ToUpper(c.valor)
			}
		case "98A", "98C", "98E":
			if c.qual == "EFFD" && ssi.VigenteDe == "" {
				ssi.VigenteDe = formatarData(c.valor)
			}
		case "22F":
			switch c.qual {
			case "MARK", "FRNR":
				if c.valor != "" {
					ssi.Produtos = append(ssi.Produtos, strings.ToUpper(c.valor))
				}
			case "PREF":
				ssi.Preferencia = strings.ToUpper(c.valor)
			}
		case "70E":
			ssi.Instrucoes = juntarNarrativa(ssi.Instrucoes, c.linhas)
		case "95P", "95Q", "95R", "95S":
			if c.qual == "CONT" { // contato da última persona lida
				if ultimoPapel != "" {
					get(ultimoPapel).Contato = parseContato(c.linhas)
				}
				break
			}
			p := personaDe(c)
			if papel := papelDe[c.qual]; papel != "" {
				*get(papel) = p
				ultimoPapel = papel
			} else if ssi.BIC == "" && c.tag == "95P" && c.qual != "SUBM" {
				ssi.BIC = strings.ToUpper(c.valor) // contraparte (dona da SSI)
				ultimoPapel = ""
			} else if c.qual == "SUBM" {
				ssi.BIC = strings.ToUpper(c.valor)
				ultimoPapel = ""
			}
		case "97A":
			papel := ultimoPapel
			if papel == "" {
				papel = "banq"
			}
			get(papel).Conta = c.valor
		}
	}
	montarPersonas(&ssi, personas)
	return ssi
}

// parseContato lê o contato (:95a CONT) de linhas rotuladas (AREA:/PESSOA:/
// EMAIL:/TEL:) ou de texto livre (detecta e-mail por '@' e telefone por dígitos).
func parseContato(linhas []string) model.Contato {
	var ct model.Contato
	for _, l := range linhas {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		rot, val := rotuloContato(l)
		switch rot {
		case "AREA", "ÁREA", "MESA", "DEPT", "DEPTO":
			ct.Area = val
		case "PESSOA", "NOME", "CONTATO", "ATTN", "RESP":
			ct.Pessoa = val
		case "EMAIL", "E-MAIL", "MAIL":
			ct.Email = val
		case "TEL", "FONE", "TELEFONE", "PHONE", "CEL":
			ct.Telefone = val
		default:
			switch {
			case strings.Contains(l, "@"):
				ct.Email = l
			case pareceTelefone(l):
				ct.Telefone = l
			case ct.Area == "":
				ct.Area = l
			case ct.Pessoa == "":
				ct.Pessoa = l
			}
		}
	}
	return ct
}

// rotuloContato separa "RÓTULO: valor" (ou "RÓTULO/valor") quando o rótulo é
// uma palavra curta de letras; senão devolve rótulo vazio e a linha como valor.
func rotuloContato(l string) (string, string) {
	sep := strings.IndexAny(l, ":/")
	if sep <= 0 || sep > 12 {
		return "", l
	}
	rot := strings.ToUpper(strings.TrimSpace(l[:sep]))
	for _, r := range rot {
		if !((r >= 'A' && r <= 'Z') || r == '-' || r == 'Á') {
			return "", l
		}
	}
	return rot, strings.TrimSpace(l[sep+1:])
}

// pareceTelefone: só dígitos e separadores comuns, com ao menos 6 dígitos.
func pareceTelefone(l string) bool {
	digitos := 0
	for _, r := range l {
		switch {
		case r >= '0' && r <= '9':
			digitos++
		case r == '+' || r == '-' || r == ' ' || r == '(' || r == ')' || r == '.':
		default:
			return false
		}
	}
	return digitos >= 6
}

func personaDe(c campo) model.Persona {
	switch c.tag {
	case "95P":
		return model.Persona{Tipo: model.Ident95P, BIC: strings.ToUpper(c.valor)}
	case "95Q":
		return model.Persona{Tipo: model.Ident95Q, Nome: c.linhas}
	case "95R":
		return model.Persona{Tipo: model.Ident95R, Esquema: strings.ToUpper(c.dss), Codigo: c.valor}
	case "95S":
		// :95S:[DSS]/tipo/país/id — c.dss = tipo de ID; c.valor = "país/id".
		p := model.Persona{Tipo: model.Ident95S, TipoID: strings.ToUpper(c.dss)}
		if partes := strings.SplitN(c.valor, "/", 2); len(partes) == 2 {
			p.Pais = strings.ToUpper(partes[0])
			p.Codigo = partes[1]
		} else {
			p.Codigo = c.valor
		}
		return p
	}
	return model.Persona{}
}

// ou devolve a se não vazio, senão b.
func ou(a, b string) string {
	if strings.TrimSpace(a) == "" {
		return b
	}
	return a
}

// formatarData converte AAAAMMDD[HHMMSS] -> AAAA-MM-DD; devolve como está se não casar.
func formatarData(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 8 {
		d := v[:8]
		for _, r := range d {
			if r < '0' || r > '9' {
				return v
			}
		}
		return d[:4] + "-" + d[4:6] + "-" + d[6:]
	}
	return v
}
