package model

import "time"

// MensagemBruta é a MT671 (ou payload JSON) recebida, arquivada para auditoria e
// reprocessamento (RF-021) e vinculada à SSI que gerou (para exibir a original).
type MensagemBruta struct {
	ID         int64     `json:"id"`
	RecebidaEm time.Time `json:"recebida_em"`
	Ref        string    `json:"ref_mensagem,omitempty"`
	Conteudo   string    `json:"conteudo"`
	Origem     string    `json:"origem"`
}

// BICBloqueado é um BIC em lista de restrição (sanções/embargo): SSIs que o
// envolvam não podem ser aplicadas (RN-013).
type BICBloqueado struct {
	BIC       string    `json:"bic"`
	Motivo    string    `json:"motivo,omitempty"`
	CriadoEm  time.Time `json:"criado_em"`
	CriadoPor string    `json:"criado_por,omitempty"`
}
