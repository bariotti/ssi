// Package mt671 traduz mensagens SWIFT MT671 (Standing Settlement Instruction
// Update Notification) nas SSIs que elas carregam.
//
// Parser PRAGMÁTICO (1ª versão, ADR-004/ADR-009): lê o formato ISO 15022 por
// tags (:TAG:conteúdo, qualificador após ':' e valor após '//') e mapeia os
// campos que o sistema modela. Trata UMA SSI por mensagem (bloco plano). Deve
// ser refinado com uma MT671 real; por isso a tela de importação mostra um
// PREVIEW editável antes de gravar.
//
// Mapeamento:
//   :20C::SEME//     -> referência da mensagem
//   :11A::...//CCC   -> moeda (ISO 4217)
//   :98A::EFFD//data -> início de vigência
//   :22F::MARK|FRNR//C -> produto(s) (:22F market area; repetível)
//   :22F::PREF//C    -> preferência (PREF/ALT1/ALT2)
//   :95a::ACCW//     -> banqueiro;  EREG/INT1 -> interm.1;  ERFE/INT2 -> interm.2
//   :95a::BENM|AUTA//-> beneficiário;  demais :95P -> contraparte (BIC)
//   :97A::...//      -> conta (:97A) da parte do mesmo qualificador (senão, banqueiro)
//   :95a::CONT//     -> contato (área/pessoa/e-mail/telefone) da última persona lida;
//                       linhas rotuladas (AREA:/PESSOA:/EMAIL:/TEL:) ou texto livre
package mt671

import (
	"strings"

	"ssi/internal/model"
)

// ErrNaoImplementado mantido por compatibilidade (não é mais retornado).
var ErrNaoImplementado = model.ErrCampo("parser de MT671 ainda não implementado")

// Resultado é o conteúdo traduzido de uma MT671.
type Resultado struct {
	RefMensagem string      `json:"ref_mensagem"`
	Funcao      string      `json:"funcao"`              // :23G: NEWM | CANC | AMND | REPL ...
	Subfuncao   string      `json:"subfuncao,omitempty"` // :23G: subcampo (DUPL/COPY/CODU)
	Remetente   string      `json:"remetente,omitempty"` // BIC do remetente (bloco 1), se houver envelope
	SSIs        []model.SSI `json:"ssis"`
}

type campo struct {
	tag    string
	qual   string
	dss    string
	valor  string
	linhas []string
}

// Parse recebe o texto cru de uma MT671 e devolve as SSIs contidas. Entende dois
// formatos: (a) ENQUADRADO — com envelope FIN {1}{2}{4-} e blocos 16R/16S, com
// um ou mais :16R:SSIDET (uma SSI por bloco), o assunto (contraparte) vindo da
// GENL (:95P::SUBM); (b) PLANO (1ª versão / retrocompatível) — campos :TAG: soltos,
// uma única SSI, assunto no primeiro :95P sem papel.
func Parse(texto string) (Resultado, error) {
	if strings.TrimSpace(texto) == "" {
		return Resultado{}, model.ErrCampo("mensagem MT671 vazia")
	}
	campos := tokenize(extrairBloco4(texto))

	// Separa campos da GENL (cabeçalho) dos grupos :16R:SSIDET.
	var genl []campo
	var grupos [][]campo
	var atual []campo
	dentro := false
	for _, c := range campos {
		if c.tag == "16R" && c.qual == "SSIDET" {
			dentro, atual = true, nil
			continue
		}
		if c.tag == "16S" && c.qual == "SSIDET" {
			dentro = false
			grupos = append(grupos, atual)
			continue
		}
		if dentro {
			atual = append(atual, c)
		} else {
			genl = append(genl, c)
		}
	}

	res := Resultado{Remetente: extrairRemetente(texto)}
	for _, c := range genl {
		if c.tag == "20C" && c.qual == "SEME" {
			res.RefMensagem = c.valor
		}
		if c.tag == "23G" {
			// :23G:FUNC[/SUBFUNC] — o código fica no qualificador (ex.: NEWM, CANC).
			res.Funcao = strings.ToUpper(c.qual)
			res.Subfuncao = strings.ToUpper(c.dss)
		}
	}

	if len(grupos) == 0 {
		// Formato PLANO: uma SSI com todos os campos (comportamento da 1ª versão).
		ssi := construir(campos, res.RefMensagem)
		if ssi.BIC == "" && ssi.Moeda == "" && len(ssi.Produtos) == 0 {
			return Resultado{}, model.ErrCampo("não reconheci campos de SSI na mensagem (confira o formato :TAG:)")
		}
		res.SSIs = []model.SSI{ssi}
		return res, nil
	}

	// Formato ENQUADRADO: o assunto (contraparte) é a parte submissora da GENL.
	bic := assuntoBIC(genl)
	for _, g := range grupos {
		ssi := construirBloco(bic, g, res.RefMensagem)
		if ssi.Moeda == "" && len(ssi.Produtos) == 0 && ssi.Banqueiro.Vazia() {
			continue // bloco sem conteúdo de SSI
		}
		res.SSIs = append(res.SSIs, ssi)
	}
	if len(res.SSIs) == 0 {
		return Resultado{}, model.ErrCampo("nenhum bloco SSIDET com conteúdo de SSI reconhecido")
	}
	return res, nil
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

// assuntoBIC descobre o BIC da contraparte (dona das SSIs) a partir da GENL:
// prioriza :95P::SUBM (parte submissora); ignora :95P::SSIR (destinatário).
func assuntoBIC(genl []campo) string {
	var fallback string
	for _, c := range genl {
		if c.tag != "95P" {
			continue
		}
		if c.qual == "SUBM" {
			return strings.ToUpper(c.valor)
		}
		if c.qual != "SSIR" && papelDe[c.qual] == "" && fallback == "" {
			fallback = strings.ToUpper(c.valor)
		}
	}
	return fallback
}

// construirBloco monta uma SSI a partir dos campos de um :16R:SSIDET, com o BIC
// da contraparte dado pela GENL.
func construirBloco(bic string, campos []campo, ref string) model.SSI {
	ssi := model.SSI{BIC: strings.ToUpper(bic), RefMensagem: ref, Origem: model.OrigemMT671}
	personas := map[string]*model.Persona{}
	get := func(papel string) *model.Persona {
		if personas[papel] == nil {
			personas[papel] = &model.Persona{}
		}
		return personas[papel]
	}
	ultimoPapel := ""
	for _, c := range campos {
		switch c.tag {
		case "11A":
			if ssi.Moeda == "" {
				ssi.Moeda = strings.ToUpper(c.valor)
			}
		case "98A":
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
		case "95P", "95Q", "95R":
			if c.qual == "CONT" {
				if ultimoPapel != "" {
					get(ultimoPapel).Contato = parseContato(c.linhas)
				}
				break
			}
			if papel := papelDe[c.qual]; papel != "" {
				*get(papel) = personaDe(c)
				ultimoPapel = papel
			}
		case "97A":
			papel := papelDe[c.qual]
			if papel == "" {
				papel = "banq"
			}
			get(papel).Conta = c.valor
		}
	}
	montarPersonas(&ssi, personas)
	return ssi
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
			// continuação (ex.: linhas extras de nome/endereço do 95Q)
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
		// formato com '/' (ex.: 95R -> QUAL/DSS/CODE)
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

var papelDe = map[string]string{
	"ACCW": "banq",
	"EREG": "int1", "INT1": "int1",
	"ERFE": "int2", "INT2": "int2",
	"BENM": "benef", "AUTA": "benef",
}

func construir(campos []campo, ref string) model.SSI {
	ssi := model.SSI{RefMensagem: ref, Origem: model.OrigemMT671}
	personas := map[string]*model.Persona{}
	get := func(papel string) *model.Persona {
		if personas[papel] == nil {
			personas[papel] = &model.Persona{}
		}
		return personas[papel]
	}
	ultimoPapel := "" // persona mais recente, para associar o contato (:95a CONT)
	for _, c := range campos {
		switch c.tag {
		case "11A":
			if ssi.Moeda == "" {
				ssi.Moeda = strings.ToUpper(c.valor)
			}
		case "98A":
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
		case "95P", "95Q", "95R":
			if c.qual == "CONT" { // contato (:95a CONT) da última persona lida
				if ultimoPapel != "" {
					get(ultimoPapel).Contato = parseContato(c.linhas)
				}
				break
			}
			p := personaDe(c)
			if papel := papelDe[c.qual]; papel != "" {
				*get(papel) = p
				ultimoPapel = papel
			} else if ssi.BIC == "" && c.tag == "95P" {
				ssi.BIC = strings.ToUpper(c.valor) // contraparte (dona da SSI)
				ultimoPapel = ""                   // contraparte não tem slot de persona
			}
		case "97A":
			papel := papelDe[c.qual]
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
	}
	return model.Persona{}
}

// formatarData converte AAAAMMDD -> AAAA-MM-DD; devolve como está se não casar.
func formatarData(v string) string {
	v = strings.TrimSpace(v)
	if len(v) == 8 {
		for _, r := range v {
			if r < '0' || r > '9' {
				return v
			}
		}
		return v[:4] + "-" + v[4:6] + "-" + v[6:]
	}
	return v
}
