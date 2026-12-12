package varredura

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"conceito-cloud/sync/internal/modelo"
)

var (
	// ErrRaizSumiu: a pasta sincronizada não existe, perdeu a marca ou tem a de outra conta. É o
	// que se vê com o disco desmontado ou a pasta trocada: nunca significa "tudo excluído".
	ErrRaizSumiu = errors.New("a pasta sincronizada não está no lugar")
	// ErrRaizAlheia acompanha ErrRaizSumiu quando a marca é de outra conta.
	ErrRaizAlheia = errors.New("a pasta é de outra conta")
	// ErrEspacoSumiu: falta a pasta de um espaço. Também não é exclusão em massa.
	ErrEspacoSumiu = errors.New("a pasta do espaço não está no lugar")
)

const nomeDaMarca = modelo.PrefixoInterno + "-raiz"

// PrepararRaiz cria a pasta, a marca e as pastas dos espaços pedidos. Repetir com a mesma
// identidade não muda nada; com a de outra conta é ErrRaizSumiu.
//
// Só chame quando a base não tiver itens ali: no primeiro uso e, depois, para um espaço novo.
// Recriar uma raiz ou um espaço que sumiu faria tudo o que havia nele parecer excluído.
func PrepararRaiz(raiz, identidade string, espacos []string) error {
	if identidade == "" {
		return errors.New("identidade vazia")
	}
	if err := conferirEspacos(espacos); err != nil {
		return err
	}
	if err := os.MkdirAll(raiz, 0o755); err != nil {
		return fmt.Errorf("não consegui criar a pasta: %w", err)
	}
	marca, err := os.ReadFile(filepath.Join(raiz, nomeDaMarca))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := gravarMarca(raiz, identidade); err != nil {
			return fmt.Errorf("não consegui marcar a pasta: %w", err)
		}
	case err != nil:
		return err
	case string(marca) != identidade:
		return fmt.Errorf("%w: %w: %s", ErrRaizSumiu, ErrRaizAlheia, raiz)
	}
	for _, e := range espacos {
		if err := os.Mkdir(filepath.Join(raiz, e), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return ConferirRaiz(raiz, identidade, espacos)
}

// RaizDeOutraConta diz se a pasta já é de uma conta diferente desta.
func RaizDeOutraConta(raiz, identidade string) bool {
	marca, err := os.ReadFile(filepath.Join(raiz, nomeDaMarca))
	return err == nil && string(marca) != identidade
}

// gravarMarca troca de uma vez: uma queda de energia não deixa uma marca pela metade.
func gravarMarca(raiz, identidade string) error {
	tmp, err := os.CreateTemp(raiz, nomeDaMarca+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(identidade)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	ocultar(tmp.Name())
	return os.Rename(tmp.Name(), filepath.Join(raiz, nomeDaMarca))
}

// ConferirRaiz diz se a raiz é mesmo a desta conta e se as pastas dos espaços estão lá.
func ConferirRaiz(raiz, identidade string, espacos []string) error {
	marca, err := os.ReadFile(filepath.Join(raiz, nomeDaMarca))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRaizSumiu, err)
	}
	if identidade == "" || string(marca) != identidade {
		return fmt.Errorf("%w: %w: %s", ErrRaizSumiu, ErrRaizAlheia, raiz)
	}
	for _, e := range espacos {
		info, err := os.Lstat(filepath.Join(raiz, e))
		if err != nil {
			return fmt.Errorf("%w: %w", ErrEspacoSumiu, err)
		}
		if !ehPasta(info) {
			return fmt.Errorf("%w: %s não é uma pasta comum", ErrEspacoSumiu, e)
		}
	}
	return nil
}

func conferirEspacos(espacos []string) error {
	vistos := map[string]bool{}
	for _, e := range espacos {
		if p := modelo.ProblemaNoNome(e); p != "" {
			return fmt.Errorf("espaço %q: %s", e, p)
		}
		if modelo.Ignorado(e) {
			return fmt.Errorf("espaço %q: este nome é ignorado pela sincronização", e)
		}
		if vistos[modelo.Chave(e)] {
			return fmt.Errorf("há dois espaços com o nome %q", e)
		}
		vistos[modelo.Chave(e)] = true
	}
	return nil
}
