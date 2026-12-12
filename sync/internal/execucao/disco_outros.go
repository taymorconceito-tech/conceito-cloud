//go:build !windows

package execucao

import (
	"io/fs"
	"os"
	"path/filepath"

	"conceito-cloud/sync/internal/modelo"
)

// nomeNoDisco acha um nome na pasta como no Windows, sem diferenciar maiúsculas.
func nomeNoDisco(pasta, nome string) (string, error) {
	if _, err := os.Lstat(filepath.Join(pasta, nome)); err == nil {
		return nome, nil
	}
	d, err := os.Open(pasta)
	if err != nil {
		return "", err
	}
	defer d.Close()
	nomes, err := d.Readdirnames(-1)
	if err != nil {
		return "", err
	}
	for _, n := range nomes {
		if modelo.Chave(n) == modelo.Chave(nome) {
			return n, nil
		}
	}
	return "", fs.ErrNotExist
}

// moverSemTrocar falha se já houver algo no destino. Aqui há um instante entre conferir e mover; no
// Windows, onde o programa roda de verdade, não.
func moverSemTrocar(de, para string) error {
	if _, err := os.Lstat(para); err == nil {
		return fs.ErrExist
	}
	return os.Rename(de, para)
}

func emUso(error) bool { return false }

func trocar(novo, atual string) error { return os.Rename(novo, atual) }
