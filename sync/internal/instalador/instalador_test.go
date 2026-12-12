package instalador

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func gravar(t *testing.T, caminho, texto string) {
	t.Helper()
	if err := os.WriteFile(caminho, []byte(texto), 0o600); err != nil {
		t.Fatal(err)
	}
}

func nomes(t *testing.T, dir string) []string {
	t.Helper()
	itens, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var n []string
	for _, i := range itens {
		n = append(n, i.Name())
	}
	return n
}

func TestColocarPrograma(t *testing.T) {
	origem := filepath.Join(t.TempDir(), "ConceitoCloud-Instalador (1).exe")
	dir := filepath.Join(t.TempDir(), "José", "ConceitoCloud")
	for _, versao := range []string{"um", "dois"} { // instala e atualiza
		gravar(t, origem, versao)
		destino, err := colocarPrograma(origem, dir)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(destino); string(b) != versao {
			t.Fatalf("ficou %q, queria %q", b, versao)
		}
		if n := nomes(t, dir); !slices.Equal(n, []string{nomeDoPrograma}) {
			t.Fatalf("sobrou algo: %v", n)
		}
	}
	// Reinstalar a partir do próprio lugar não pode perder o programa.
	if _, err := colocarPrograma(filepath.Join(dir, nomeDoPrograma), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := colocarPrograma(filepath.Join(dir, "não existe"), dir); err == nil {
		t.Fatal("queria erro")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, nomeDoPrograma)); string(b) != "dois" {
		t.Fatalf("uma falha mexeu no programa: %q", b)
	}
}

func TestLimparSoApagaOQueEDoPrograma(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a[b]")
	if err := os.MkdirAll(filepath.Join(dir, "config.json.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"config.json", "estado.db", "estado.db-wal", "estado.db.antigo-20261212-101010",
		"sincronizacao.log", "sincronizacao.log.1", nomeDoIcone, nomeDoPrograma, "contrato.docx", "estado.docx"} {
		gravar(t, filepath.Join(dir, n), "x")
	}
	if err := limpar(dir); err != nil {
		t.Fatal(err)
	}
	if n := nomes(t, dir); !slices.Equal(n, []string{nomeDoPrograma, "config.json.d", "contrato.docx", "estado.docx"}) {
		t.Fatalf("ficou %v", n)
	}
	if err := limpar(filepath.Join(dir, "não existe")); err != nil {
		t.Fatal(err)
	}
}
