//go:build !windows

package tunel

import (
	"os"
	"os/exec"
)

func achar(programa string) (string, error) {
	p, err := exec.LookPath(programa)
	if err != nil {
		return "", ErrSemSSH
	}
	return p, nil
}

func esconder(*exec.Cmd) {}

func iniciarPreso(cmd *exec.Cmd) (soltar func(), err error) { return func() {}, cmd.Start() }

func soDoDono(caminho string) error { return os.Chmod(caminho, 0o600) }
