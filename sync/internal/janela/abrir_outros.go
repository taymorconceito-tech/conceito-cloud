//go:build !windows

package janela

import "os/exec"

// Fora do Windows isto serve só ao desenvolvimento.
func abrirNavegador(endereco, _ string) error { return exec.Command("xdg-open", endereco).Run() }
