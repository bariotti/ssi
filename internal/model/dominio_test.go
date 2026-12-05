package model

import "testing"

// Garante que os domínios (produto :22F: e moeda ISO 4217) estão íntegros:
// sem duplicatas, siglas no formato certo e com os valores-chave presentes.
func TestDominiosIntegros(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Produtos {
		if seen[p.Codigo] {
			t.Fatalf("produto duplicado: %s", p.Codigo)
		}
		seen[p.Codigo] = true
	}
	if !ProdutoValido("FOEX") || !ProdutoValido(ProdutoCuringa) {
		t.Fatal("produtos esperados ausentes (FOEX/ANYY)")
	}

	seen = map[string]bool{}
	for _, m := range Moedas {
		if len(m.Codigo) != 3 {
			t.Fatalf("moeda com código ISO 4217 inválido: %q", m.Codigo)
		}
		if seen[m.Codigo] {
			t.Fatalf("moeda duplicada: %s", m.Codigo)
		}
		seen[m.Codigo] = true
	}
	for _, c := range []string{"USD", "EUR", "BRL", "GBP", "JPY", "CHF"} {
		if !MoedaValida(c) {
			t.Fatalf("moeda esperada ausente: %s", c)
		}
	}
}

// Regras e cobertura do :22F: (famílias, ANYY, duplicatas).
func TestProdutosRegrasECobertura(t *testing.T) {
	if ValidarProdutos([]string{"ANYY", "FOEX"}) == nil {
		t.Fatal("ANYY não pode combinar com outros")
	}
	if ValidarProdutos([]string{"TREA", "FOEX"}) == nil {
		t.Fatal("família TREA não coexiste com seu membro FOEX")
	}
	if ValidarProdutos([]string{"FOEX", "FOEX"}) == nil {
		t.Fatal("duplicata deveria falhar")
	}
	if err := ValidarProdutos([]string{"TREA", "SECU"}); err != nil {
		t.Fatalf("TREA + SECU (avulso) deveria ser válido: %v", err)
	}
	if !Cobre([]string{"TREA"}, "FOEX") {
		t.Fatal("TREA deve cobrir FOEX")
	}
	if !Cobre([]string{"ANYY"}, "SECU") {
		t.Fatal("ANYY deve cobrir qualquer produto")
	}
	if Cobre([]string{"SECU"}, "FOEX") {
		t.Fatal("SECU não cobre FOEX")
	}
	if n := NormalizarProdutos([]string{" foex ", "DERI", "foex"}); len(n) != 2 || n[0] != "DERI" || n[1] != "FOEX" {
		t.Fatalf("normalização/ordenação erradas: %+v", n)
	}
}
