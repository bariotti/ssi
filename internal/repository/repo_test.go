package repository

import (
	"fmt"
	"path/filepath"
	"testing"

	"ssi/internal/db"
	"ssi/internal/model"
)

func novoRepo(t *testing.T) *Repo {
	t.Helper()
	conn, err := db.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("abrir: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return New(conn)
}

// Trilha encadeada por hash: íntegra ao gravar, e adulteração é detectada.
func TestAuditoriaHashChain(t *testing.T) {
	r := novoRepo(t)
	for i := 0; i < 3; i++ {
		if err := r.Auditar(model.EventoAuditoria{Ator: "u", Acao: "teste", Detalhe: fmt.Sprintf("e%d", i)}); err != nil {
			t.Fatalf("auditar: %v", err)
		}
	}
	if ok, _, err := r.VerificarAuditoria(); err != nil || !ok {
		t.Fatalf("cadeia deveria estar íntegra: ok=%v err=%v", ok, err)
	}
	// Adultera um evento diretamente no banco (simula fraude no SGBD).
	if _, err := r.db.Exec(`UPDATE auditoria SET detalhe='HACK' WHERE id=2`); err != nil {
		t.Fatalf("tamper: %v", err)
	}
	ok, bad, err := r.VerificarAuditoria()
	if err != nil {
		t.Fatalf("verificar: %v", err)
	}
	if ok || bad != 2 {
		t.Fatalf("esperava detecção no evento 2, veio ok=%v bad=%d", ok, bad)
	}
}

// Triggers de banco garantem a relação 1:1 entre EQ3 e BIC.
func TestEQ3TriggerConflito(t *testing.T) {
	r := novoRepo(t)
	base := model.SSI{BIC: "CITIUS33", Moeda: "EUR", Produtos: []string{"FOEX"}, EQ3: "EQ3-1"}
	if _, err := r.Salvar(base, model.OrigemManual, "", "u"); err != nil {
		t.Fatalf("salvar base: %v", err)
	}
	// Outro BIC com o mesmo EQ3 -> trigger barra.
	if _, err := r.Salvar(model.SSI{BIC: "BARCGB22", Moeda: "GBP", Produtos: []string{"FOEX"}, EQ3: "EQ3-1"}, model.OrigemManual, "", "u"); err == nil {
		t.Fatal("esperava bloqueio do trigger: EQ3 em outra contraparte")
	}
	// Mesmo BIC com outro EQ3 -> trigger barra.
	if _, err := r.Salvar(model.SSI{BIC: "CITIUS33", Moeda: "USD", Produtos: []string{"SECU"}, EQ3: "EQ3-2"}, model.OrigemManual, "", "u"); err == nil {
		t.Fatal("esperava bloqueio do trigger: contraparte com outro EQ3")
	}
	// Mesma contraparte e mesmo EQ3, outra chave de mercado -> permitido.
	if _, err := r.Salvar(model.SSI{BIC: "CITIUS33", Moeda: "USD", Produtos: []string{"SECU"}, EQ3: "EQ3-1"}, model.OrigemManual, "", "u"); err != nil {
		t.Fatalf("mesma contraparte+EQ3 deveria passar: %v", err)
	}
}
