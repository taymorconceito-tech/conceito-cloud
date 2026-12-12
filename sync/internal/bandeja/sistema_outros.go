//go:build !windows

package bandeja

import (
	"context"
	"log"
	"os"
	"os/exec"

	"fyne.io/systray"
)

// Fora do Windows isto serve só ao desenvolvimento.

const sinalDeAtalho = "_"

func dadosDoIcone(f figura) []byte { return emPNG(f, 48) }

// esperarBarra recusa já quando não há D-Bus: sem ele a biblioteca entra em pânico ao encerrar.
func esperarBarra(ctx context.Context) error {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return ErrSemIcone
	}
	return ctx.Err()
}

func ignorarDesligamentoCancelado() {}

func interruptor() func() { return systray.Quit }

type sistemaReal struct{ argumentos []string }

func (sistemaReal) abrir(alvo string) error {
	if !ehEndereco(alvo) {
		if i, err := os.Stat(alvo); err != nil || !i.IsDir() {
			return errSemPasta
		}
	}
	return exec.Command("xdg-open", alvo).Run()
}

// confirmar não tem janela para perguntar; sem pergunta, nada é excluído.
func (sistemaReal) confirmar(context.Context, string) bool { return false }

func (sistemaReal) avisar(_ context.Context, texto string) { log.Print(texto) }
