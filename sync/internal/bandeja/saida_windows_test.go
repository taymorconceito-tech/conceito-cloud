package bandeja

import (
	"context"
	"testing"
)

func TestPedirSaida(t *testing.T) {
	dir := t.TempDir()
	if err := PedirSaida(dir); err != nil {
		t.Fatalf("sem programa aberto: %v", err)
	}
	soltar, err := InstanciaUnica(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, parar := context.WithCancel(t.Context())
	AoPedirSaida(dir, parar)
	go func() { <-ctx.Done(); soltar() }()
	if err := PedirSaida(dir); err != nil {
		t.Fatal(err)
	}
}
