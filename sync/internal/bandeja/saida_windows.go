package bandeja

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sys/windows"
)

// prazoDaSaida dá tempo de a sincronização parar no meio de um arquivo.
const prazoDaSaida = 30 * time.Second

const (
	pedidoSair   = `Local\ConceitoCloudSair-`
	pedidoPainel = `Local\ConceitoCloudPainel-`
)

// AoPedirSaida chama parar quando o instalador pedir, com PedirSaida, que o programa feche. dir é
// config.Diretorio. Se não der para escutar, o instalador pede à pessoa que feche pelo ícone.
func AoPedirSaida(dir string, parar context.CancelFunc) { escutar(pedidoSair, dir, parar) }

// AoPedirPainel chama mostrar quando a pessoa abre o programa de novo, com ele já aberto.
func AoPedirPainel(dir string, mostrar func()) { escutar(pedidoPainel, dir, mostrar) }

// PedirPainel devolve false se não houver programa aberto escutando.
func PedirPainel(dir string) bool { return sinalizar(pedidoPainel, dir) }

func escutar(pedido, dir string, f func()) {
	nome, err := nomeDaConta(pedido, dir)
	if err != nil {
		return
	}
	h, err := windows.CreateEvent(nil, 0, 0, nome)
	if h == 0 || err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return
	}
	go func() {
		// Sem fechar h: ele vale até o processo acabar.
		for {
			if r, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil || r != windows.WAIT_OBJECT_0 {
				return
			}
			f()
		}
	}()
}

func sinalizar(pedido, dir string) bool {
	nome, err := nomeDaConta(pedido, dir)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, nome)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return windows.SetEvent(h) == nil
}

// PedirSaida fecha o programa aberto nesta conta, se houver, e espera ele terminar. O erro é
// ErrJaRodando se ele não fechar a tempo.
func PedirSaida(dir string) error {
	sinalizar(pedidoSair, dir)
	for limite := time.Now().Add(prazoDaSaida); ; time.Sleep(200 * time.Millisecond) {
		soltar, err := InstanciaUnica(dir)
		if err == nil {
			soltar()
			return nil
		}
		if !errors.Is(err, ErrJaRodando) || time.Now().After(limite) {
			return err
		}
	}
}
