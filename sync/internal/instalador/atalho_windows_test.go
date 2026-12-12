package instalador

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCriarAtalho(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	atalho := filepath.Join(dir, "Conceito Cloud é.lnk")
	for range 2 { // a atualização grava por cima
		if err := criarAtalho(atalho, exe, dir, exe); err != nil {
			t.Fatal(err)
		}
	}
	if i, err := os.Stat(atalho); err != nil || i.Size() == 0 {
		t.Fatalf("atalho não gravado: %v", err)
	}
}
