package bandeja

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
)

// InstanciaUnica garante um só programa por conta, identificada pela pasta de configuração (ver
// config.Diretorio). Se já houver um, o erro é ErrJaRodando. Chame soltar ao encerrar; se o
// processo morrer, o Windows solta sozinho.
func InstanciaUnica(dir string) (soltar func(), err error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// Global: a mesma conta pode estar aberta em duas sessões, e a pasta é uma só.
	nome, err := windows.UTF16PtrFromString(fmt.Sprintf(`Global\ConceitoCloudSync-%x`, sha256.Sum256([]byte(strings.ToLower(abs)))))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, nome)
	// Acesso negado: já existe, criado por um processo com mais privilégios.
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return nil, ErrJaRodando
	}
	if err != nil {
		return nil, fmt.Errorf("não consegui conferir se o programa já está aberto: %w", err)
	}
	return sync.OnceFunc(func() { _ = windows.CloseHandle(h) }), nil
}
