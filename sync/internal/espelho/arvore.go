// Package espelho mantém no computador uma cópia da árvore da nuvem, a partir da listagem e do
// registro de mudanças.
package espelho

import (
	"strings"
	"sync"

	"conceito-cloud/sync/internal/estado"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/nuvem"
)

type vaga struct{ espaco, pai, chave string }

// Arvore é a nuvem em memória, com consulta por ID e por caminho. Pode ser usada por várias
// goroutines.
type Arvore struct {
	trava   sync.Mutex
	nomes   map[string]string // nome do espaço, pelo ID
	espacos map[string]string // ID do espaço, pela chave do nome
	itens   map[string]estado.ItemRemoto
	em      map[vaga]string
}

// Carregar lê a árvore guardada.
func Carregar(e *estado.Estado) (*Arvore, error) {
	a := &Arvore{nomes: map[string]string{}, espacos: map[string]string{}, itens: map[string]estado.ItemRemoto{}, em: map[vaga]string{}}
	espacos, err := e.Espacos()
	if err != nil {
		return nil, err
	}
	for _, x := range espacos {
		a.nomes[x.ID] = x.Nome
		a.espacos[modelo.Chave(x.Nome)] = x.ID
	}
	itens, err := e.Arvore()
	if err != nil {
		return nil, err
	}
	for _, i := range itens {
		a.Por(i)
	}
	return a, nil
}

func vagaDe(i estado.ItemRemoto) vaga { return vaga{i.EspacoID, i.PaiID, modelo.Chave(i.Nome)} }

func (a *Arvore) Item(id string) (estado.ItemRemoto, bool) {
	a.trava.Lock()
	defer a.trava.Unlock()
	i, ok := a.itens[id]
	return i, ok
}

// Caminho é vazio se o item, ou alguma pasta acima dele, não é conhecido.
func (a *Arvore) Caminho(id string) modelo.Caminho {
	a.trava.Lock()
	defer a.trava.Unlock()
	return a.caminho(id)
}

func (a *Arvore) caminho(id string) modelo.Caminho {
	i, ok := a.itens[id]
	if !ok || a.nomes[i.EspacoID] == "" {
		return ""
	}
	nomes := []string{i.Nome}
	for voltas := 0; i.PaiID != ""; voltas++ {
		if i, ok = a.itens[i.PaiID]; !ok || voltas > len(a.itens) {
			return ""
		}
		nomes = append(nomes, i.Nome)
	}
	nomes = append(nomes, a.nomes[i.EspacoID])
	for x, y := 0, len(nomes)-1; x < y; x, y = x+1, y-1 {
		nomes[x], nomes[y] = nomes[y], nomes[x]
	}
	return strings.Join(nomes, "/")
}

// Pasta acha uma pasta, ou a raiz de um espaço, pelo caminho.
func (a *Arvore) Pasta(c modelo.Caminho) (nuvem.Local, bool) {
	a.trava.Lock()
	defer a.trava.Unlock()
	nomes := strings.Split(modelo.Chave(c), "/")
	l := nuvem.Local{EspacoID: a.espacos[nomes[0]]}
	if l.EspacoID == "" {
		return nuvem.Local{}, false
	}
	for _, n := range nomes[1:] {
		id := a.em[vaga{l.EspacoID, l.PastaID, n}]
		if id == "" || !a.itens[id].Pasta {
			return nuvem.Local{}, false
		}
		l.PastaID = id
	}
	return l, true
}

// Filho devolve o ID do item com este nome, ou vazio.
func (a *Arvore) Filho(l nuvem.Local, nome string) string {
	a.trava.Lock()
	defer a.trava.Unlock()
	return a.em[vaga{l.EspacoID, l.PastaID, modelo.Chave(nome)}]
}

// Por cria ou atualiza um item.
func (a *Arvore) Por(i estado.ItemRemoto) {
	a.trava.Lock()
	defer a.trava.Unlock()
	a.tirar(i.ID)
	a.itens[i.ID] = i
	a.em[vagaDe(i)] = i.ID
}

// Tirar remove um item. O que estiver dentro dele fica sem caminho.
func (a *Arvore) Tirar(id string) {
	a.trava.Lock()
	defer a.trava.Unlock()
	a.tirar(id)
}

func (a *Arvore) tirar(id string) {
	if i, ok := a.itens[id]; ok {
		delete(a.itens, id)
		if a.em[vagaDe(i)] == id {
			delete(a.em, vagaDe(i))
		}
	}
}
