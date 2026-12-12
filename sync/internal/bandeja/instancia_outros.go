//go:build !windows

package bandeja

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// InstanciaUnica garante um só programa por conta, identificada pela pasta de configuração (ver
// config.Diretorio). Se já houver um, o erro é ErrJaRodando. Chame soltar ao encerrar; se o
// processo morrer, o sistema solta sozinho.
func InstanciaUnica(dir string) (soltar func(), err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// O arquivo fica: apagá-lo deixaria dois programas com travas em arquivos diferentes.
	f, err := os.OpenFile(filepath.Join(dir, "instancia.trava"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrJaRodando
		}
		return nil, fmt.Errorf("não consegui conferir se o programa já está aberto: %w", err)
	}
	return sync.OnceFunc(func() { f.Close() }), nil
}
