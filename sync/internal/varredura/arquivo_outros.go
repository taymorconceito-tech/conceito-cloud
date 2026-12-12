//go:build !windows

package varredura

import (
	"io/fs"
	"os"
	"syscall"
)

// abrirParaLer não segue um link nem espera um FIFO que tenha tomado o lugar do arquivo.
func abrirParaLer(caminho string) (*os.File, error) {
	return os.OpenFile(caminho, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

// bloqueado só acontece no Windows.
func bloqueado(error) bool { return false }

// soNaNuvem só acontece no Windows.
func soNaNuvem(fs.FileInfo) bool { return false }

// ocultar não faz nada: o ponto no começo do nome já esconde.
func ocultar(string) {}
