package execucao

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/varredura"
)

// achado é um lugar no disco. Se nada existe ali, info é nulo e nome é o pedido.
type achado struct {
	abs, nome string
	info      fs.FileInfo
}

// achar desce pasta por pasta até c. Recusa passar por um link ou junção, que levaria para fora da
// pasta sincronizada, e devolve o nome como está no disco. Sem as pastas acima, é ErrMudou.
func (r *rodada) achar(c modelo.Caminho) (achado, bool, error) {
	nomes := strings.Split(c, "/")
	p := achado{abs: r.Raiz}
	for k, nome := range nomes {
		if problema := modelo.ProblemaNoNome(nome); problema != "" {
			return p, false, fmt.Errorf("%s: %s", c, problema)
		}
		ultimo := k == len(nomes)-1
		real, err := nomeNoDisco(p.abs, nome)
		if errors.Is(err, fs.ErrNotExist) {
			if !ultimo {
				return p, false, mudou("a pasta %q não está aqui", strings.Join(nomes[:k+1], "/"))
			}
			return achado{abs: filepath.Join(p.abs, nome), nome: nome}, false, nil
		}
		if err != nil {
			return p, false, err
		}
		p.abs, p.nome = filepath.Join(p.abs, real), real
		if p.info, err = os.Lstat(p.abs); err != nil {
			return p, false, err
		}
		if !ultimo && !varredura.EhPasta(p.info) {
			return p, false, mudou("%q não é uma pasta", strings.Join(nomes[:k+1], "/"))
		}
	}
	return p, true, nil
}

// soIgnorados confere que a pasta não guarda nada além do que a sincronização ignora.
func soIgnorados(abs string) error {
	entradas, err := os.ReadDir(abs)
	if err != nil {
		return err
	}
	for _, e := range entradas {
		if !modelo.Ignorado(e.Name()) {
			return mudou("a pasta daqui não está vazia")
		}
	}
	return nil
}

const (
	pastaDosExcluidos  = modelo.PrefixoInterno + "-excluidos"
	guardaDosExcluidos = 30 * 24 * time.Hour
)

// descartar manda para a lixeira do sistema. Se ela não puder receber, guarda o item por 30 dias
// numa pasta escondida da sincronização. Nunca apaga de vez.
func descartar(raiz, abs string) error {
	if naLixeira(abs) {
		return nil
	}
	pasta := filepath.Join(raiz, pastaDosExcluidos)
	if err := os.MkdirAll(pasta, 0o755); err != nil {
		return err
	}
	// Uma pasta para cada, com a data no nome: a do arquivo é a da última edição, não a da exclusão.
	sua, err := os.MkdirTemp(pasta, time.Now().UTC().Format("20060102-150405-*"))
	if err != nil {
		return err
	}
	if err := os.Rename(abs, filepath.Join(sua, filepath.Base(abs))); err != nil {
		os.Remove(sua)
		return err
	}
	return nil
}

// Limpar apaga as sobras do próprio programa: downloads interrompidos e excluídos com mais de 30
// dias. Chame ao iniciar, sem nenhuma execução em andamento.
func Limpar(raiz string, agora time.Time) error {
	entradas, err := os.ReadDir(raiz)
	if err != nil {
		return err
	}
	var erros []error
	for _, e := range entradas {
		if n := e.Name(); strings.HasPrefix(n, modelo.PrefixoInterno+"-") && strings.HasSuffix(n, ".tmp") && e.Type().IsRegular() {
			erros = append(erros, os.Remove(filepath.Join(raiz, n)))
		}
	}
	guardados, err := os.ReadDir(filepath.Join(raiz, pastaDosExcluidos))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		erros = append(erros, err)
	}
	for _, e := range guardados {
		if len(e.Name()) < 15 {
			continue
		}
		quando, err := time.Parse("20060102-150405", e.Name()[:15])
		if err == nil && agora.Sub(quando) > guardaDosExcluidos {
			erros = append(erros, os.RemoveAll(filepath.Join(raiz, pastaDosExcluidos, e.Name())))
		}
	}
	return errors.Join(erros...)
}
