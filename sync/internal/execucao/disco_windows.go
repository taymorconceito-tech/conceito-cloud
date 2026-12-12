package execucao

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/windows"

	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/varredura"
)

// nomeNoDisco pergunta ao Windows como o nome está escrito. Os nomes já conferidos não têm
// curingas.
func nomeNoDisco(pasta, nome string) (string, error) {
	p, err := windows.UTF16PtrFromString(varredura.Longo(filepath.Join(pasta, nome)))
	if err != nil {
		return "", err
	}
	var dados windows.Win32finddata
	h, err := windows.FindFirstFile(p, &dados)
	if err != nil {
		return "", &fs.PathError{Op: "procurar", Path: filepath.Join(pasta, nome), Err: err}
	}
	windows.FindClose(h)
	real := windows.UTF16ToString(dados.FileName[:])
	// O nome curto de outro arquivo (PROGRA~1) também é achado.
	if modelo.Chave(real) != modelo.Chave(nome) {
		return "", fmt.Errorf("o Windows usa o nome %q para %q", nome, real)
	}
	return real, nil
}

// moverSemTrocar falha se já houver algo no destino.
func moverSemTrocar(de, para string) error {
	d, err := windows.UTF16PtrFromString(varredura.Longo(de))
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(varredura.Longo(para))
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(d, p, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &fs.PathError{Op: "mover", Path: de, Err: err}
	}
	return nil
}

// emUso: outro programa está com o arquivo, ou algo dentro da pasta, aberto. O Windows responde
// "acesso negado" ao mover uma pasta nessa situação.
func emUso(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, fs.ErrExist)
}

// trocar põe novo no lugar de atual, de uma vez. Só volta com a troca gravada no disco: o estado
// registra em seguida que ela aconteceu.
func trocar(novo, atual string) error {
	d, err := windows.UTF16PtrFromString(varredura.Longo(novo))
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(varredura.Longo(atual))
	if err != nil {
		return err
	}
	const opcoes = windows.MOVEFILE_REPLACE_EXISTING | windows.MOVEFILE_WRITE_THROUGH
	err = windows.MoveFileEx(d, p, opcoes)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// O Windows não substitui um arquivo marcado como somente leitura.
		if a, e := windows.GetFileAttributes(p); e == nil && a&windows.FILE_ATTRIBUTE_READONLY != 0 {
			if e := windows.SetFileAttributes(p, a&^windows.FILE_ATTRIBUTE_READONLY); e == nil {
				err = windows.MoveFileEx(d, p, opcoes)
			}
		}
	}
	if err != nil {
		return &fs.PathError{Op: "substituir", Path: atual, Err: err}
	}
	return nil
}
