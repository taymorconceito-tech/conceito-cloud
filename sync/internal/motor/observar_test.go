package motor

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

func TestObservar(t *testing.T) {
	raiz := t.TempDir()
	certo(t, os.MkdirAll(filepath.Join(raiz, "a", "b"), 0o755))
	ctx, cancelar := context.WithCancel(context.Background())
	comecou, mudou, fim := make(chan struct{}), make(chan struct{}, 1), make(chan error, 1)
	go func() { fim <- observar(ctx, raiz, func() { close(comecou) }, func() { cutucar(mudou) }) }()
	<-comecou
	sossegar := func() {
		for {
			select {
			case <-mudou:
			case <-time.After(150 * time.Millisecond):
				return
			}
		}
	}
	percebe := func(oque string, f func() error) {
		t.Helper()
		sossegar()
		certo(t, f())
		select {
		case <-mudou:
		case <-time.After(3 * time.Second):
			t.Fatal("não percebeu:", oque)
		}
	}
	gravar := func(c string) func() error {
		return func() error { return os.WriteFile(filepath.Join(raiz, c), []byte(c), 0o644) }
	}
	renomear := func(de, para string) func() error {
		return func() error { return os.Rename(filepath.Join(raiz, de), filepath.Join(raiz, para)) }
	}
	percebe("arquivo no fundo", gravar("a/b/x"))
	for i, nome := range []string{"c", "d", "c", "d", "c"} { // a ordem dos eventos varia: insiste
		antes := []string{"a", "c", "d", "c", "d"}[i]
		percebe("renomear "+antes, renomear(antes, nome))
		percebe("arquivo na pasta renomeada", gravar(nome+"/y"+nome))
		percebe("arquivo dentro dela", gravar(nome+"/b/z"))
	}
	percebe("pastas novas", func() error { return os.MkdirAll(filepath.Join(raiz, "n", "m"), 0o755) })
	percebe("arquivo na pasta nova", gravar("n/m/x"))
	percebe("excluir", func() error { return os.Remove(filepath.Join(raiz, "n", "m", "x")) })

	sossegar()
	certo(t, gravar(modelo.PrefixoInterno+"-1.tmp")())
	select {
	case <-mudou:
		t.Error("reagiu ao próprio programa")
	case <-time.After(300 * time.Millisecond):
	}
	cancelar()
	select {
	case <-fim:
	case <-time.After(3 * time.Second):
		t.Fatal("não parou")
	}
}
