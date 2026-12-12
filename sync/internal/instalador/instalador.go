// Package instalador põe o programa no lugar, com atalho e entrada em "Aplicativos instalados", e
// desfaz tudo isso. O instalador é o próprio programa, aberto de qualquer outro lugar. Vale só para
// a conta atual do Windows, então não pede administrador.
package instalador

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"conceito-cloud/sync/internal/tunel"
)

const (
	nomeDoPrograma = "conceito-sync.exe"
	nomeDoIcone    = "conceito.ico"
	fimDoAntigo    = ".antigo"
)

// Diretorio é onde o programa fica. Não segue CONCEITO_SYNC_DIR: essa muda a conta, não o programa.
func Diretorio() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ConceitoCloud"), nil
}

// Instalado diz se este processo é o programa já no lugar, e não o instalador.
func Instalado() bool {
	dir, err := Diretorio()
	if err != nil {
		return false
	}
	exe, err := os.Executable()
	return err == nil && mesmoArquivo(exe, filepath.Join(dir, nomeDoPrograma))
}

func mesmoArquivo(a, b string) bool {
	ia, erroA := os.Stat(a)
	ib, erroB := os.Stat(b)
	return erroA == nil && erroB == nil && os.SameFile(ia, ib)
}

// colocarPrograma copia origem para dir. A cópia só entra no lugar depois de inteira no disco; se
// algo falhar, o programa que já estava lá continua.
func colocarPrograma(origem, dir string) (destino string, err error) {
	destino = filepath.Join(dir, nomeDoPrograma)
	if mesmoArquivo(origem, destino) {
		return destino, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	de, err := os.Open(origem)
	if err != nil {
		return "", err
	}
	defer de.Close()
	tmp, err := os.CreateTemp(dir, "programa-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, de)
	if err == nil {
		err = tmp.Chmod(0o700)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", fmt.Errorf("não consegui copiar o programa: %w", err)
	}
	// O Windows não deixa substituir um programa aberto, mas deixa mudar o nome dele.
	antigo := destino + fimDoAntigo
	_ = os.Remove(antigo)
	temAntigo := true
	if err := os.Rename(destino, antigo); errors.Is(err, fs.ErrNotExist) {
		temAntigo = false
	} else if err != nil {
		return "", fmt.Errorf("não consegui trocar o programa antigo: %w", err)
	}
	if err := os.Rename(tmp.Name(), destino); err != nil {
		if temAntigo {
			err = errors.Join(err, os.Rename(antigo, destino))
		}
		return "", fmt.Errorf("não consegui pôr o programa no lugar: %w", err)
	}
	_ = os.Remove(antigo)
	return destino, nil
}

// limpar apaga de dir só o que é deste programa, pelo nome. O resto fica, e a pasta também, se
// sobrar algo nela: a pessoa pode ter guardado arquivos ali.
func limpar(dir string) error {
	ssh := tunel.Pasta(dir)
	err := limparNomes(ssh, tunel.Arquivos)
	_ = os.Remove(ssh) // só sai vazia
	return errors.Join(err, limparNomes(dir, []string{"config.json", "config-*.tmp", "programa-*.tmp", "estado.db", "estado.db-wal",
		"estado.db-shm", "estado.db.antigo-*", "sincronizacao.log", "sincronizacao.log.1", "instancia.trava", nomeDoIcone, nomeDoPrograma + fimDoAntigo}))
}

func limparNomes(dir string, modelos []string) error {
	var erros []error
	for _, modelo := range modelos {
		// Glob não serve: um colchete no caminho da pasta viraria parte do modelo.
		itens, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, i := range itens {
			if ok, _ := filepath.Match(modelo, i.Name()); ok && i.Type().IsRegular() {
				if err := os.Remove(filepath.Join(dir, i.Name())); err != nil {
					erros = append(erros, err)
				}
			}
		}
	}
	return errors.Join(erros...)
}
