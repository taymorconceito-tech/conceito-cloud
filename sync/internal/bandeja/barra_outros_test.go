//go:build !windows

package bandeja

import (
	"context"
	"errors"
	"testing"

	"conceito-cloud/sync/internal/modelo"
)

// A biblioteca guarda os itens mesmo sem D-Bus: dá para conferir o que chega a ela.
func TestBarraReal(t *testing.T) {
	b := novaBarra()
	ctx, parar := context.WithCancel(context.Background())
	defer parar()
	cliques := make(chan item)
	b.encaminhar(ctx, cliques)
	aplicar := func(s modelo.Status) {
		v := montar(s, meioDia)
		b.icone(v.figura)
		b.dica(v.dica)
		for i, l := range v.itens {
			b.item(item(i), l)
		}
	}
	aplicar(esperando(60))
	if b.oculto[itemExcluir] || b.itens[itemExcluir].Disabled() || !b.itens[itemPausar].Disabled() || !b.oculto[itemAvisos] {
		t.Error("menu da confirmação errado")
	}
	aplicar(modelo.Status{Estado: modelo.Pausado, Avisos: []modelo.Aviso{{Caminho: "a_b"}}})
	if !b.oculto[itemExcluir] || b.oculto[itemRetomar] || b.oculto[itemAviso] || !b.oculto[itemAviso+1] {
		t.Error("menu pausado errado")
	}
	for _, i := range []item{itemExcluir, itemSair} {
		b.itens[i].ClickedCh <- struct{}{}
		if got := <-cliques; got != i {
			t.Errorf("clique em %d chegou como %d", i, got)
		}
	}
}

func TestSemDBusNaoHaIcone(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	if err := esperarBarra(context.Background()); !errors.Is(err, ErrSemIcone) {
		t.Errorf("veio %v", err)
	}
}
