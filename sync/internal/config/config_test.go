package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizarServidor(t *testing.T) {
	casos := map[string]string{
		"nuvem.ts.net":                "https://nuvem.ts.net",
		" https://Nuvem.ts.net/e/1 ":  "https://nuvem.ts.net",
		"https://nuvem.ts.net:8444/":  "https://nuvem.ts.net:8444",
		"http://localhost:8080":       "http://localhost:8080",
		"http://127.0.0.1:3000/":      "http://127.0.0.1:3000",
		"http://[::1]:3000":           "http://[::1]:3000",
		"http://nuvem.ts.net":         "",
		"http://localhost.mau.com":    "",
		"ftp://nuvem.ts.net":          "",
		"https://eu:senha@nuvem.net/": "",
		"https://":                    "",
		"":                            "",
	}
	for entrada, quer := range casos {
		got, err := NormalizarServidor(entrada)
		if got != quer || (err != nil) != (quer == "") {
			t.Errorf("%q: veio %q, %v; queria %q", entrada, got, err, quer)
		}
	}
}

func TestGravarELer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "novo")
	if _, err := Ler(dir); !errors.Is(err, ErrNaoConfigurado) {
		t.Fatalf("sem arquivo: %v", err)
	}
	quer := Config{Servidor: "https://n.ts.net", Usuario: "ana@x.com", Pasta: "/x/ção"}
	for range 2 { // a segunda vez substitui
		if err := quer.Gravar(dir); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := Ler(dir); err != nil || got != quer {
		t.Fatalf("veio %+v, %v", got, err)
	}
	if sobras, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(sobras) > 0 {
		t.Errorf("sobrou %v", sobras)
	}
	if err := errors.Join(Apagar(dir), Apagar(dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := Ler(dir); !errors.Is(err, ErrNaoConfigurado) {
		t.Fatalf("depois de apagar: %v", err)
	}
}

func TestPrepararPasta(t *testing.T) {
	casa := t.TempDir()
	t.Setenv("HOME", casa)
	t.Setenv("USERPROFILE", casa)
	for _, ruim := range []string{"", "  ", filepath.VolumeName(casa) + string(filepath.Separator), casa} {
		if p, err := PrepararPasta(ruim); err == nil {
			t.Errorf("aceitou %q como %q", ruim, p)
		}
	}
	p, err := PrepararPasta(filepath.Join(casa, "a", "Nuvem"))
	if err != nil {
		t.Fatal(err)
	}
	if i, err := os.Stat(p); err != nil || !i.IsDir() {
		t.Fatal("não criou a pasta")
	}
}
