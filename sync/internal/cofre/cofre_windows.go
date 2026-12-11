package cofre

import (
	"errors"

	"github.com/danieljoos/wincred"
)

func Guardar(servidor, usuario, senha string) error {
	c := wincred.NewGenericCredential(alvo(servidor, usuario))
	c.UserName = usuario
	c.CredentialBlob = []byte(senha)
	c.Persist = wincred.PersistLocalMachine
	return c.Write()
}

func Ler(servidor, usuario string) (string, error) {
	c, err := wincred.GetGenericCredential(alvo(servidor, usuario))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return "", ErrSemSenha
	}
	if err != nil {
		return "", err
	}
	return string(c.CredentialBlob), nil
}

func Apagar(servidor, usuario string) error {
	c, err := wincred.GetGenericCredential(alvo(servidor, usuario))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return c.Delete()
}
