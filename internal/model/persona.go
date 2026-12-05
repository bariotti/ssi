package model

import "strings"

// Tipos de identificação de persona — opções do campo :95a da MT671.
const (
	Ident95P = "95P" // BIC (8 ou 11): :4!c//4!a2!a2!c[3!c]
	Ident95Q = "95Q" // Nome e endereço (até 4 linhas de 35): :4!c//4*35x
	Ident95R = "95R" // Clearing/proprietário (ex. ABA): :4!c/8c/34x
	Ident95S = "95S" // ID alternativo: :4!c/[8c]/4!c/2!a/30x (tipo de ID + país + código)
)

// Tipos de ID aceitos na opção :95S (quando sem Data Source Scheme), conforme a
// MT671: identificação alternativa de uma parte.
var TiposID95S = map[string]bool{
	"ARNU": true, "CCPT": true, "CHTY": true, "CORP": true,
	"DRLC": true, "EMPL": true, "FIIN": true, "TXID": true,
}

// Limites de preenchimento conforme a MT671 (ISO 15022).
const (
	limBICCurto  = 8
	limBICLongo  = 11
	limLinhaQ    = 35 // cada linha de nome/endereço (95Q)
	limLinhasQ   = 4  // número de linhas (95Q)
	limEsquemaR  = 8  // data source scheme (95R)
	limCodigoR   = 34 // código proprietário (95R)
	limCodigo95S = 30 // ID alternativo (95S)
	limConta97A  = 35 // conta :97A
	limContato   = 70  // :95a CONT — área/pessoa/telefone
	limEmail     = 100 // :95a CONT — e-mail
)

// Persona identifica um elo da cadeia de liquidação via campo :95a da MT671,
// em uma das três formas (95P/95Q/95R), mais a conta de caixa (:97A) opcional.
type Persona struct {
	Tipo    string   `json:"tipo"`              // 95P | 95Q | 95R
	BIC     string   `json:"bic,omitempty"`     // 95P
	Nome    []string `json:"nome,omitempty"`    // 95Q: até 4 linhas de 35
	Esquema string   `json:"esquema,omitempty"` // 95R: data source scheme (clearing), ≤8
	Codigo  string   `json:"codigo,omitempty"`  // 95R: código proprietário (ex. ABA), ≤34; 95S: ID alternativo ≤30
	TipoID  string   `json:"tipo_id,omitempty"` // 95S: tipo de identificação (ARNU/CCPT/...), 4!c
	Pais    string   `json:"pais,omitempty"`    // 95S: país (ISO 3166), 2!a
	Conta   string   `json:"conta,omitempty"`   // :97A conta de caixa, ≤35

	// Contato (:95a atributo CONT, opcional): área/pessoa/e-mail/telefone para
	// dúvidas sobre esta SSI. Não participa da identidade da persona (Vazia).
	Contato Contato `json:"contato,omitempty"`
}

// Contato detalha o ponto de contato de uma persona (campo :95a, atributo CONT
// da MT671): área, pessoa, e-mail e telefone para esclarecer dúvidas da SSI.
type Contato struct {
	Area     string `json:"area,omitempty"`
	Pessoa   string `json:"pessoa,omitempty"`
	Email    string `json:"email,omitempty"`
	Telefone string `json:"telefone,omitempty"`
}

// Vazio indica que nenhum dado de contato foi informado.
func (c Contato) Vazio() bool {
	return c.Area == "" && c.Pessoa == "" && c.Email == "" && c.Telefone == ""
}

// Normalizar limpa espaços dos campos de contato.
func (c *Contato) Normalizar() {
	c.Area = strings.TrimSpace(c.Area)
	c.Pessoa = strings.TrimSpace(c.Pessoa)
	c.Email = strings.TrimSpace(c.Email)
	c.Telefone = strings.TrimSpace(c.Telefone)
}

// Validar checa limites de tamanho e formato básico de e-mail do contato.
func (c Contato) Validar(papel string) error {
	if len(c.Area) > limContato {
		return ErrCampo(papel + ": área de contato excede 70 caracteres")
	}
	if len(c.Pessoa) > limContato {
		return ErrCampo(papel + ": pessoa de contato excede 70 caracteres")
	}
	if len(c.Telefone) > limContato {
		return ErrCampo(papel + ": telefone de contato excede 70 caracteres")
	}
	if c.Email != "" {
		if len(c.Email) > limEmail {
			return ErrCampo(papel + ": e-mail de contato excede 100 caracteres")
		}
		if !strings.Contains(c.Email, "@") || strings.ContainsAny(c.Email, " \t") {
			return ErrCampo(papel + ": e-mail de contato inválido")
		}
	}
	return nil
}

// Vazia indica que nenhum dado identificador foi informado.
func (p *Persona) Vazia() bool {
	return p.BIC == "" && len(p.Nome) == 0 && p.Esquema == "" && p.Codigo == "" &&
		p.TipoID == "" && p.Pais == "" && p.Conta == ""
}

// Normalizar limpa espaços, põe códigos em maiúsculas e aplica o tipo default.
func (p *Persona) Normalizar() {
	p.Tipo = strings.ToUpper(strings.TrimSpace(p.Tipo))
	p.BIC = strings.ToUpper(strings.TrimSpace(p.BIC))
	p.Esquema = strings.ToUpper(strings.TrimSpace(p.Esquema))
	p.Codigo = strings.TrimSpace(p.Codigo)
	p.TipoID = strings.ToUpper(strings.TrimSpace(p.TipoID))
	p.Pais = strings.ToUpper(strings.TrimSpace(p.Pais))
	p.Conta = strings.TrimSpace(p.Conta)
	var nome []string
	for _, l := range p.Nome {
		if l = strings.TrimSpace(l); l != "" {
			nome = append(nome, l)
		}
	}
	p.Nome = nome
	p.Contato.Normalizar()
	if p.Tipo == "" && !p.Vazia() {
		p.Tipo = Ident95P
	}
}

// Validar checa os limites do campo :95a (e da conta :97A) para o papel dado.
func (p *Persona) Validar(papel string) error {
	if len(p.Conta) > limConta97A {
		return ErrCampo(papel + ": conta excede 35 caracteres (:97A)")
	}
	if err := p.Contato.Validar(papel); err != nil {
		return err
	}
	switch p.Tipo {
	case Ident95P:
		if n := len(p.BIC); n != limBICCurto && n != limBICLongo {
			return ErrCampo(papel + ": BIC (:95P) deve ter 8 ou 11 caracteres")
		}
	case Ident95Q:
		if len(p.Nome) == 0 {
			return ErrCampo(papel + ": informe nome/endereço (:95Q)")
		}
		if len(p.Nome) > limLinhasQ {
			return ErrCampo(papel + ": :95Q aceita no máximo 4 linhas")
		}
		for _, l := range p.Nome {
			if len(l) > limLinhaQ {
				return ErrCampo(papel + ": linha de nome/endereço excede 35 caracteres (:95Q)")
			}
		}
	case Ident95R:
		if p.Esquema == "" {
			return ErrCampo(papel + ": informe o clearing/data source scheme (:95R)")
		}
		if len(p.Esquema) > limEsquemaR {
			return ErrCampo(papel + ": data source scheme excede 8 caracteres (:95R)")
		}
		if p.Codigo == "" {
			return ErrCampo(papel + ": informe o código (:95R)")
		}
		if len(p.Codigo) > limCodigoR {
			return ErrCampo(papel + ": código excede 34 caracteres (:95R)")
		}
	case Ident95S:
		if p.Codigo == "" {
			return ErrCampo(papel + ": informe o ID alternativo (:95S)")
		}
		if len(p.Codigo) > limCodigo95S {
			return ErrCampo(papel + ": ID alternativo excede 30 caracteres (:95S)")
		}
		if p.TipoID != "" && !TiposID95S[p.TipoID] {
			return ErrCampo(papel + ": tipo de ID inválido (:95S) — use ARNU/CCPT/CHTY/CORP/DRLC/EMPL/FIIN/TXID")
		}
		if p.Pais != "" && len(p.Pais) != 2 {
			return ErrCampo(papel + ": país (:95S) deve ter 2 letras (ISO 3166)")
		}
	default:
		return ErrCampo(papel + ": tipo de identificação inválido (use 95P, 95Q, 95R ou 95S)")
	}
	return nil
}
