//go:build !windows

package motor

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"

	"conceito-cloud/sync/internal/modelo"
)

// observar chama mudou a cada mudança em qualquer nível da pasta, e comecou quando já está olhando.
// Só volta com ctx ou com uma falha, depois da qual mudanças podem ter passado.
func observar(ctx context.Context, raiz string, comecou, mudou func()) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	juntar := func(pasta string) error {
		return filepath.WalkDir(pasta, func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && p != raiz {
				return nil // sumiu no meio
			}
			if err != nil || !d.IsDir() {
				return err
			}
			if p != raiz && strings.HasPrefix(d.Name(), modelo.PrefixoInterno) {
				return fs.SkipDir
			}
			return w.Add(p)
		})
	}
	if err := juntar(raiz); err != nil {
		return err
	}
	comecou()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-w.Errors:
			return err
		case e := <-w.Events:
			if strings.HasPrefix(filepath.Base(e.Name), modelo.PrefixoInterno) || e.Op == fsnotify.Chmod {
				continue
			}
			if e.Name == raiz && e.Has(fsnotify.Remove|fsnotify.Rename) {
				mudou()
				return errors.New("a pasta saiu do lugar")
			}
			novo := e.Name
			if e.Has(fsnotify.Rename) {
				// A biblioteca esquece a pasta renomeada depois de avisar da criação com o nome novo, e leva
				// junto a observação que tínhamos acabado de pôr. Este é o último evento: refaz tudo.
				novo = raiz
			}
			if e.Has(fsnotify.Create | fsnotify.Rename) {
				if err := juntar(novo); err != nil {
					return err
				}
			}
			mudou()
		}
	}
}
