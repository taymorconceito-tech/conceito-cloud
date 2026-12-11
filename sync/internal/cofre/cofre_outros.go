//go:build !windows

package cofre

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"conceito-cloud/sync/internal/config"
)

// Fora do Windows o programa só roda em desenvolvimento e testes: um arquivo que só o dono lê.

func arquivo() (string, error) {
	dir, err := config.Diretorio()
	return filepath.Join(dir, "senhas.json"), err
}

func abrir() (map[string]string, string, error) {
	m := map[string]string{}
	nome, err := arquivo()
	if err != nil {
		return nil, "", err
	}
	b, err := os.ReadFile(nome)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nome, nil
	}
	if err != nil {
		return nil, "", err
	}
	return m, nome, json.Unmarshal(b, &m)
}

func gravar(nome string, m map[string]string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(nome), 0o700); err != nil {
		return err
	}
	return os.WriteFile(nome, b, 0o600)
}

func Guardar(servidor, usuario, senha string) error {
	m, nome, err := abrir()
	if err != nil {
		return err
	}
	m[alvo(servidor, usuario)] = senha
	return gravar(nome, m)
}

func Ler(servidor, usuario string) (string, error) {
	m, _, err := abrir()
	if err != nil {
		return "", err
	}
	if s, ok := m[alvo(servidor, usuario)]; ok {
		return s, nil
	}
	return "", ErrSemSenha
}

func Apagar(servidor, usuario string) error {
	m, nome, err := abrir()
	if err != nil || len(m) == 0 {
		return err
	}
	delete(m, alvo(servidor, usuario))
	return gravar(nome, m)
}
