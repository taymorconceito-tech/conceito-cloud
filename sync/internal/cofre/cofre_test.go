package cofre

import (
	"errors"
	"testing"
)

func TestCofre(t *testing.T) {
	t.Setenv("CONCEITO_SYNC_DIR", t.TempDir())
	const s, u = "https://teste.invalid", "teste@exemplo.com"
	t.Cleanup(func() { _ = Apagar(s, u) })
	if _, err := Ler(s, u); !errors.Is(err, ErrSemSenha) {
		t.Fatalf("vazio: %v", err)
	}
	for _, senha := range []string{"primeira", "segunda ç"} {
		if err := Guardar(s, u, senha); err != nil {
			t.Fatal(err)
		}
		if got, err := Ler(s, u); err != nil || got != senha {
			t.Fatalf("veio %q, %v", got, err)
		}
	}
	if _, err := Ler(s, "outra@exemplo.com"); !errors.Is(err, ErrSemSenha) {
		t.Fatalf("outra conta: %v", err)
	}
	if err := errors.Join(Apagar(s, u), Apagar(s, u)); err != nil {
		t.Fatal(err)
	}
	if _, err := Ler(s, u); !errors.Is(err, ErrSemSenha) {
		t.Fatalf("depois de apagar: %v", err)
	}
}
