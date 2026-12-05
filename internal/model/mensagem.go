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
