package estado

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

type Espaco struct {
	ID, Nome, Tipo string
}

// ItemRemoto é um item da nuvem preso à pasta onde está, e não a um caminho: mover ou renomear
// uma pasta muda só a linha dela.
type ItemRemoto struct {
	ID       string
	EspacoID string
	// PaiID é vazio na raiz do espaço.
	PaiID   string
	Nome    string
	Pasta   bool
	Tamanho int64
	Etag    string
	Mtime   time.Time
}

// Posicao é até onde o registro de mudanças já está em Remotos. ok falso significa que a nuvem
// nunca foi listada por inteiro: a árvore vazia não quer dizer que tudo foi excluído.
func (o operacoes) Posicao() (posicao int64, ok bool, err error) {
	var n sql.NullInt64
	err = o.q.QueryRow("SELECT posicao FROM geral").Scan(&n)
	return n.Int64, n.Valid, traduzir(err)
}

// GravarPosicao deve ir na mesma Transacao das mudanças que ela representa.
func (o operacoes) GravarPosicao(posicao int64) error {
	_, err := o.exec("UPDATE geral SET posicao = ?", posicao)
	return err
}

// Geracao é a da nuvem de que vieram a árvore e a base. Vazia se ainda não há nenhuma.
func (o operacoes) Geracao() (geracao string, err error) {
	err = o.q.QueryRow("SELECT geracao FROM geral").Scan(&geracao)
	return geracao, traduzir(err)
}

// ComecarGeracao esquece tudo o que se sabia da nuvem, inclusive a base: com ela, o que a nuvem
// perdeu pareceria excluído lá, e o que voltou ao antigo pareceria editado. Sem ela, os dois lados
// são comparados de novo, e o que difere vira cópia de conflito.
func (o operacoes) ComecarGeracao(geracao string, posicao int64) error {
	return o.atomico(func(o operacoes) error {
		for _, c := range []string{"DELETE FROM base", "DELETE FROM espacos", "DELETE FROM envios"} {
			if _, err := o.exec(c); err != nil {
				return err
			}
		}
		_, err := o.exec("UPDATE geral SET geracao = ?, posicao = ?", geracao, posicao)
		return err
	})
}

// Espacos em ordem de nome.
func (o operacoes) Espacos() ([]Espaco, error) {
	return consultar(o, func(scan func(...any) error) (e Espaco, err error) {
		return e, scan(&e.ID, &e.Nome, &e.Tipo)
	}, "SELECT id, nome, tipo FROM espacos ORDER BY nome, id")
}

// SubstituirEspacos deixa só estes. A árvore dos que saem vai junto; a dos que ficam não muda. Um
// espaço novo, ou que voltou, fica em PorListar até SubstituirArvore.
func (o operacoes) SubstituirEspacos(espacos []Espaco) error {
	return o.atomico(func(o operacoes) error {
		atuais, err := o.Espacos()
		if err != nil {
			return err
		}
		for _, a := range atuais {
			if !slices.ContainsFunc(espacos, func(e Espaco) bool { return e.ID == a.ID }) {
				if _, err := o.exec("DELETE FROM espacos WHERE id = ?", a.ID); err != nil {
					return err
				}
			}
		}
		for _, e := range espacos {
			if _, err := o.exec(`INSERT INTO espacos (id, nome, tipo) VALUES (?, ?, ?)
				ON CONFLICT (id) DO UPDATE SET nome = excluded.nome, tipo = excluded.tipo`, e.ID, e.Nome, e.Tipo); err != nil {
				return err
			}
		}
		return nil
	})
}

// SubstituirArvore troca tudo o que se sabia do espaço por uma listagem completa.
func (o operacoes) SubstituirArvore(espacoID string, itens []ItemRemoto) error {
	return o.atomico(func(o operacoes) error {
		n, err := o.exec("UPDATE espacos SET listado = 1 WHERE id = ?", espacoID)
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: espaço desconhecido: %s", ErrArvoreRemota, espacoID)
		}
		if _, err := o.exec("DELETE FROM remotos WHERE espaco = ?", espacoID); err != nil {
			return err
		}
		for _, i := range itens {
			if i.EspacoID != espacoID {
				return fmt.Errorf("o item %s é de outro espaço", i.ID)
			}
			if err := o.gravarRemoto(i, true); err != nil {
				return err
			}
		}
		return nil
	})
}

// SubstituirConteudo troca tudo o que se sabia de dentro de uma pasta por uma listagem completa
// dela: itens é a subárvore inteira, sem a própria pasta.
func (o operacoes) SubstituirConteudo(pastaID string, itens []ItemRemoto) error {
	return o.atomico(func(o operacoes) error {
		dentro := map[string]bool{pastaID: true}
		for _, i := range itens {
			if i.Pasta {
				dentro[i.ID] = true
			}
		}
		// O que se sabia dos itens também sai: um deles pode ter vindo de outro lugar.
		for _, i := range itens {
			if i.ID == pastaID || !dentro[i.PaiID] {
				return fmt.Errorf("%w: o item %s não é da pasta %s", ErrArvoreRemota, i.ID, pastaID)
			}
			if err := o.RemoverRemoto(i.ID); err != nil {
				return err
			}
		}
		if _, err := o.exec(descendentes+"DELETE FROM remotos WHERE id IN (SELECT id FROM dentro) AND id <> ?1", pastaID); err != nil {
			return err
		}
		n, err := o.exec("UPDATE remotos SET listado = 1 WHERE id = ? AND pasta", pastaID)
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: pasta desconhecida: %s", ErrArvoreRemota, pastaID)
		}
		for _, i := range itens {
			if err := o.gravarRemoto(i, true); err != nil {
				return err
			}
		}
		return nil
	})
}

// PorListar diz de quais espaços e pastas ainda não se conhece o conteúdo. Enquanto houver algum,
// Remotos falha. Os espaços se resolvem com SubstituirArvore e as pastas com SubstituirConteudo.
// Uma listagem pode resolver várias pastas (as de dentro vão junto): consulte de novo após cada uma.
func (o operacoes) PorListar() (espacos []Espaco, pastas []ItemRemoto, err error) {
	espacos, err = consultar(o, func(scan func(...any) error) (e Espaco, err error) {
		return e, scan(&e.ID, &e.Nome, &e.Tipo)
	}, "SELECT id, nome, tipo FROM espacos WHERE NOT listado ORDER BY nome, id")
	if err != nil {
		return nil, nil, err
	}
	pastas, err = consultar(o, lerRemoto, "SELECT "+colunasRemoto+" FROM remotos WHERE NOT listado ORDER BY id")
	if err != nil {
		return nil, nil, err
	}
	return espacos, pastas, nil
}

// GravarRemoto cria ou atualiza um item. O espaço precisa ser conhecido. O pai pode chegar
// depois, no mesmo lote.
//
// Uma pasta que não era conhecida fica em PorListar: o servidor registra uma linha só quando ela é
// copiada, restaurada ou muda de espaço, sem falar do que há dentro. Por isso, aplique as mudanças
// na ordem do registro, com todos os "delete": pular um deles guardaria um conteúdo velho.
func (o operacoes) GravarRemoto(i ItemRemoto) error {
	if !i.Pasta {
		return o.gravarRemoto(i, true)
	}
	return o.atomico(func(o operacoes) error {
		if err := o.gravarRemoto(i, false); err != nil {
			return err
		}
		// Pasta que mudou de espaço leva o conteúdo.
		_, err := o.exec(descendentes+"UPDATE remotos SET espaco = ?2 WHERE id IN (SELECT id FROM dentro) AND espaco <> ?2", i.ID, i.EspacoID)
		return err
	})
}

// descendentes usa UNION, e não UNION ALL, para terminar mesmo se houver um ciclo.
const descendentes = `WITH RECURSIVE dentro (id) AS (
	SELECT ?1 UNION SELECT r.id FROM remotos r JOIN dentro d ON r.pai = d.id) `

// gravarRemoto com listado falso não esquece que o conteúdo de uma pasta já era conhecido.
func (o operacoes) gravarRemoto(i ItemRemoto, listado bool) error {
	// Um ID vazio se confundiria com a raiz do espaço.
	if i.ID == "" {
		return fmt.Errorf("%w: item sem ID", ErrArvoreRemota)
	}
	_, err := o.exec(`INSERT INTO remotos (id, espaco, pai, nome, pasta, tamanho, etag, mtime, listado) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET espaco = excluded.espaco, pai = excluded.pai, nome = excluded.nome,
			pasta = excluded.pasta, tamanho = excluded.tamanho, etag = excluded.etag, mtime = excluded.mtime,
			listado = excluded.listado OR (remotos.pasta AND remotos.listado)`,
		i.ID, i.EspacoID, i.PaiID, i.Nome, i.Pasta, i.Tamanho, i.Etag, gravarMtime(i.Mtime), listado)
	return err
}

// RemoverRemoto tira o item e tudo o que está dentro dele. Repetir não é erro. Se for uma pasta e
// ela voltar por GravarRemoto, o conteúdo precisa ser listado de novo.
func (o operacoes) RemoverRemoto(id string) error {
	if id == "" {
		return nil // "" é a raiz de todos os espaços, não um item
	}
	_, err := o.exec(descendentes+"DELETE FROM remotos WHERE id IN (SELECT id FROM dentro)", id)
	return err
}

type noRemoto struct {
	modelo.Remoto
	nome, pai, espaco, nomeEspaco string
	listado, visto                bool
}

// soNaNuvem são as letras que fazem chaveDoNome, na api, distinguir nomes que modelo.Chave iguala:
// o İ, que lá vira dois caracteres, e o sigma, que em fim de palavra vira ς.
const soNaNuvem = "İΣ"

// Remotos monta os caminhos da árvore inteira, em ordem. Se algo não fechar ou ainda não foi
// listado, devolve ErrArvoreRemota e nenhum item: uma árvore pela metade pareceria exclusão.
//
// Dois itens podem vir com a mesma modelo.Chave se a nuvem os distingue (ver soNaNuvem).
func (o operacoes) Remotos() ([]modelo.Remoto, error) {
	nos, err := consultar(o, func(scan func(...any) error) (*noRemoto, error) {
		var n noRemoto
		var mtime sql.NullInt64
		err := scan(&n.ID, &n.pai, &n.nome, &n.Pasta, &n.Tamanho, &n.Etag, &mtime, &n.listado, &n.espaco, &n.nomeEspaco)
		n.Mtime = lerMtime(mtime)
		return &n, err
	}, `SELECT r.id, r.pai, r.nome, r.pasta, r.tamanho, r.etag, r.mtime, r.listado, e.id, e.nome
		FROM remotos r JOIN espacos e ON e.id = r.espaco
		UNION ALL SELECT '', '', '', 1, 0, '', NULL, 0, id, nome FROM espacos WHERE NOT listado
		ORDER BY 1`) // numa consulta só, para as duas partes verem o mesmo momento
	if err != nil {
		return nil, err
	}
	porID := make(map[string]*noRemoto, len(nos))
	espacoDe := map[string]string{}
	for _, n := range nos {
		if !n.listado {
			return nil, fmt.Errorf("%w: falta listar %q em %q", ErrArvoreRemota, n.nome, n.nomeEspaco)
		}
		porID[n.ID] = n
		if n.nome == "" || strings.Contains(n.nome, "/") || n.nomeEspaco == "" || strings.Contains(n.nomeEspaco, "/") {
			return nil, fmt.Errorf("%w: nome impossível %q em %q", ErrArvoreRemota, n.nome, n.nomeEspaco)
		}
		chave := modelo.Chave(n.nomeEspaco)
		if outro, ok := espacoDe[chave]; ok && outro != n.espaco {
			return nil, fmt.Errorf("%w: dois espaços com o nome %q", ErrArvoreRemota, n.nomeEspaco)
		}
		espacoDe[chave] = n.espaco
	}
	todos := make([]modelo.Remoto, 0, len(nos))
	donos := make(map[string]*noRemoto, len(nos))
	var subida []*noRemoto
	for _, n := range nos {
		// Sobe até a raiz ou até uma pasta de caminho já conhecido, e volta completando.
		subida = subida[:0]
		for a := n; a.Caminho == ""; {
			if a.visto {
				return nil, fmt.Errorf("%w: a pasta %s está dentro de si mesma", ErrArvoreRemota, a.ID)
			}
			a.visto = true
			subida = append(subida, a)
			if a.pai == "" {
				break
			}
			pai, ok := porID[a.pai]
			if !ok || !pai.Pasta || pai.espaco != a.espaco {
				return nil, fmt.Errorf("%w: o item %s está numa pasta desconhecida (%s)", ErrArvoreRemota, a.ID, a.pai)
			}
			a = pai
		}
		for _, a := range slices.Backward(subida) {
			prefixo := a.nomeEspaco
			if a.pai != "" {
				prefixo = porID[a.pai].Caminho
			}
			a.Caminho = prefixo + "/" + a.nome
		}
		chave := modelo.Chave(n.Caminho)
		// Se a nuvem não os distinguiria, a árvore é que está velha, e listar de novo resolve.
		if outro, ok := donos[chave]; ok && !strings.ContainsAny(n.Caminho+outro.Caminho, soNaNuvem) {
			return nil, fmt.Errorf("%w: %q é de dois itens (%s e %s)", ErrArvoreRemota, n.Caminho, outro.ID, n.ID)
		}
		donos[chave] = n
		todos = append(todos, n.Remoto)
	}
	slices.SortFunc(todos, func(a, b modelo.Remoto) int { return strings.Compare(a.Caminho, b.Caminho) })
	return todos, nil
}

// Arvore devolve os itens da nuvem como estão guardados, sem conferir se a árvore fecha. Para
// comparar com o disco, use Remotos.
func (o operacoes) Arvore() ([]ItemRemoto, error) {
	return consultar(o, lerRemoto, "SELECT "+colunasRemoto+" FROM remotos ORDER BY id")
}

const colunasRemoto = "id, espaco, pai, nome, pasta, tamanho, etag, mtime"

func lerRemoto(scan func(...any) error) (ItemRemoto, error) {
	var i ItemRemoto
	var mtime sql.NullInt64
	err := scan(&i.ID, &i.EspacoID, &i.PaiID, &i.Nome, &i.Pasta, &i.Tamanho, &i.Etag, &mtime)
	i.Mtime = lerMtime(mtime)
	return i, err
}
