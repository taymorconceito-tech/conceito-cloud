package espelho

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"conceito-cloud/sync/internal/estado"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/nuvem"
)

const (
	// paralelas é quantas consultas vão ao mesmo tempo.
	paralelas = 6
	// muitas: com mais itens mudados que isto, listar tudo de novo sai mais barato.
	muitas = 1000
	// voltas é quantas vezes insistir enquanto a nuvem muda durante a leitura.
	voltas = 8
)

// ErrInstavel: a nuvem não parou de mudar enquanto era lida. O próximo ciclo tenta de novo.
var ErrInstavel = errors.New("a nuvem está mudando; nova tentativa em seguida")

// Converter põe um item da API no formato guardado. A ETag das pastas não é de conteúdo e fica de
// fora, como em modelo.Base.
func Converter(i nuvem.Item, espacoID string) estado.ItemRemoto {
	r := estado.ItemRemoto{ID: i.ID, EspacoID: espacoID, PaiID: i.PastaID, Nome: i.Nome, Pasta: i.EhPasta(),
		Tamanho: i.Tamanho, Etag: i.Etag, Mtime: i.Mtime}
	if r.Pasta {
		r.Etag, r.Tamanho = "", 0
	}
	return r
}

// Atualizar alcança a nuvem e devolve a árvore inteira. Com erro, nada se sabe: nunca trate como
// árvore vazia.
func Atualizar(ctx context.Context, c *nuvem.Cliente, e *estado.Estado) ([]modelo.Remoto, error) {
	if err := atualizarEspacos(ctx, c, e); err != nil {
		return nil, err
	}
	refeita := false
	for volta := range voltas {
		if err := aplicarMudancas(ctx, c, e); err != nil {
			return nil, err
		}
		listou, err := listarPendentes(ctx, c, e)
		if err != nil {
			return nil, err
		}
		if listou {
			continue // o que mudou durante a listagem está no registro
		}
		rs, err := e.Remotos()
		if !errors.Is(err, estado.ErrArvoreRemota) {
			return rs, err
		}
		// Um item pode ter entrado numa pasta criada depois da última leitura: a próxima resolve. Se
		// nem assim, a cópia está errada.
		if volta >= 2 && !refeita {
			refeita = true
			if err := Refazer(e); err != nil {
				return nil, err
			}
		}
	}
	return nil, ErrInstavel
}

// Refazer esquece a árvore guardada. A próxima Atualizar lista tudo. A posição continua valendo:
// repetir mudanças já vistas não altera o resultado.
func Refazer(e *estado.Estado) error {
	return e.Transacao(func(tx estado.Tx) error {
		espacos, err := tx.Espacos()
		if err != nil {
			return err
		}
		return errors.Join(tx.SubstituirEspacos(nil), tx.SubstituirEspacos(espacos))
	})
}

func atualizarEspacos(ctx context.Context, c *nuvem.Cliente, e *estado.Estado) error {
	vieram, err := c.Espacos(ctx)
	if err != nil {
		return err
	}
	// Toda conta tem ao menos o espaço da empresa.
	if len(vieram) == 0 || slices.ContainsFunc(vieram, func(x nuvem.Espaco) bool { return x.ID == "" || x.Nome == "" }) {
		return fmt.Errorf("%w: resposta inesperada", nuvem.ErrSemConexao)
	}
	// Lida antes de qualquer listagem: o que mudar no meio volta no registro.
	atual, geracao, err := c.PosicaoAtual(ctx)
	if err != nil {
		return err
	}
	guardados, err := e.Espacos()
	if err != nil {
		return err
	}
	espacos := make([]estado.Espaco, len(vieram))
	for k, x := range vieram {
		espacos[k] = estado.Espaco{ID: x.ID, Nome: x.Nome, Tipo: x.Tipo}
		// O nome da pasta aqui é o do primeiro dia: trocá-lo pareceria mover tudo.
		for _, g := range guardados {
			if g.ID == x.ID {
				espacos[k].Nome = g.Nome
			}
		}
	}
	posicao, ok, err := e.Posicao()
	if err != nil {
		return err
	}
	conhecida, err := e.Geracao()
	if err != nil {
		return err
	}
	return e.Transacao(func(tx estado.Tx) error {
		// Outra geração, ou o registro andou para trás: a nuvem foi restaurada de um backup.
		if !ok || geracao != conhecida || atual < posicao {
			if err := tx.ComecarGeracao(geracao, atual); err != nil {
				return err
			}
		}
		return tx.SubstituirEspacos(espacos)
	})
}

func aplicarMudancas(ctx context.Context, c *nuvem.Cliente, e *estado.Estado) error {
	desde, _, err := e.Posicao()
	if err != nil {
		return err
	}
	geracao, err := e.Geracao()
	if err != nil {
		return err
	}
	mudancas, posicao, err := c.Mudancas(ctx, desde, geracao)
	if err != nil || len(mudancas) == 0 {
		return err
	}
	a, err := Carregar(e)
	if err != nil {
		return err
	}
	mudancas = slices.DeleteFunc(mudancas, func(m nuvem.Mudanca) bool { return a.nomes[m.EspacoID] == "" })

	// O registro não traz o item inteiro. Só se pergunta pelos que a cópia ainda não tem assim:
	// as mudanças feitas daqui já estão nela.
	espaco := map[string]string{}
	var buscar []string
	for _, m := range mudancas {
		switch _, jaVai := espaco[m.ItemID]; {
		case m.Tipo == "delete":
			a.Tirar(m.ItemID)
		case jaVai:
			espaco[m.ItemID] = m.EspacoID
		case !a.confere(m):
			espaco[m.ItemID] = m.EspacoID
			buscar = append(buscar, m.ItemID)
		}
	}
	if len(buscar) > muitas {
		if err := Refazer(e); err != nil {
			return err
		}
		return e.GravarPosicao(posicao)
	}
	var trava sync.Mutex
	agora := map[string]nuvem.Item{}
	err = emParalelo(ctx, buscar, func(ctx context.Context, id string) error {
		i, err := c.Item(ctx, id)
		if nuvem.TemStatus(err, 404) {
			return nil // excluído depois; a linha disso ainda vem
		}
		if err == nil && i.ID != id {
			err = fmt.Errorf("%w: resposta inesperada", nuvem.ErrSemConexao)
		}
		if err != nil {
			return err
		}
		trava.Lock()
		defer trava.Unlock()
		agora[id] = i
		return nil
	})
	if err != nil {
		return err
	}
	return e.Transacao(func(tx estado.Tx) error {
		for _, m := range mudancas {
			var err error
			_, buscado := espaco[m.ItemID]
			i, existe := agora[m.ItemID]
			switch {
			case m.Tipo == "delete", buscado && !existe:
				err = tx.RemoverRemoto(m.ItemID)
			case buscado:
				err = tx.GravarRemoto(Converter(i, espaco[m.ItemID]))
			}
			if err != nil {
				return err
			}
		}
		return tx.GravarPosicao(posicao)
	})
}

// confere diz se a cópia já tem o item como esta mudança o deixou.
func (a *Arvore) confere(m nuvem.Mudanca) bool {
	a.trava.Lock()
	defer a.trava.Unlock()
	i, ok := a.itens[m.ItemID]
	return ok && i.EspacoID == m.EspacoID && (i.Pasta || i.Etag == m.Etag) &&
		a.caminho(m.ItemID) == a.nomes[m.EspacoID]+"/"+strings.TrimPrefix(m.Caminho, "/")
}

// listarPendentes resolve o que a cópia sabe que não conhece por dentro.
func listarPendentes(ctx context.Context, c *nuvem.Cliente, e *estado.Estado) (listou bool, err error) {
	sumiram := map[string]bool{}
	for {
		espacos, pastas, err := e.PorListar()
		if err != nil {
			return listou, err
		}
		pastas = slices.DeleteFunc(pastas, func(p estado.ItemRemoto) bool { return sumiram[p.ID] })
		if len(espacos)+len(pastas) == 0 {
			return listou, nil
		}
		listou = true
		if len(espacos) > 0 {
			itens, err := listarTudo(ctx, c, nuvem.Local{EspacoID: espacos[0].ID})
			if err != nil {
				return listou, err
			}
			if err := e.SubstituirArvore(espacos[0].ID, itens); err != nil {
				return listou, err
			}
			continue
		}
		p := pastas[0]
		itens, err := listarTudo(ctx, c, nuvem.Local{EspacoID: p.EspacoID, PastaID: p.ID})
		if nuvem.TemStatus(err, 404) {
			sumiram[p.ID] = true // a exclusão está no registro
			continue
		}
		if err != nil {
			return listou, err
		}
		if err := e.SubstituirConteudo(p.ID, itens); err != nil {
			return listou, err
		}
	}
}

// listarTudo devolve a subárvore. O que mudar durante a leitura fica para o registro.
func listarTudo(ctx context.Context, c *nuvem.Cliente, raiz nuvem.Local) ([]estado.ItemRemoto, error) {
	var trava sync.Mutex
	visto := map[string]bool{raiz.PastaID: true}
	var todos []estado.ItemRemoto
	nivel := []string{raiz.PastaID}
	for len(nivel) > 0 {
		var proximo []string
		err := emParalelo(ctx, nivel, func(ctx context.Context, pasta string) error {
			itens, err := c.Listar(ctx, nuvem.Local{EspacoID: raiz.EspacoID, PastaID: pasta})
			if nuvem.TemStatus(err, 404) && pasta != raiz.PastaID {
				return nil // sumiu no meio da leitura
			}
			if err != nil {
				return err
			}
			trava.Lock()
			defer trava.Unlock()
			for _, i := range itens {
				// Movido de uma pasta para outra durante a leitura, apareceria duas vezes.
				if visto[i.ID] {
					continue
				}
				visto[i.ID] = true
				i.PastaID = pasta
				todos = append(todos, Converter(i, raiz.EspacoID))
				if i.EhPasta() {
					proximo = append(proximo, i.ID)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		nivel = proximo
	}
	return todos, nil
}

// emParalelo para no primeiro erro e o devolve.
func emParalelo[T any](ctx context.Context, v []T, f func(context.Context, T) error) error {
	ctx, cancelar := context.WithCancelCause(ctx)
	defer cancelar(nil)
	vagas := make(chan struct{}, paralelas)
	var grupo sync.WaitGroup
	for _, x := range v {
		select {
		case vagas <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		grupo.Go(func() {
			defer func() { <-vagas }()
			if err := f(ctx, x); err != nil {
				cancelar(err)
			}
		})
	}
	grupo.Wait()
	return context.Cause(ctx)
}
