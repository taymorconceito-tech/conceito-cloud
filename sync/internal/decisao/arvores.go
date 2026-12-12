package decisao

import (
	"cmp"
	"slices"
	"strings"

	"conceito-cloud/sync/internal/modelo"
)

// noLocal é um item da varredura antes de se saber de quem ele é.
type noLocal struct {
	modelo.Local
	chave string
	pai   *noLocal // nulo no primeiro nível
	dono  *item
	// parado: existe, mas não se mexe nele agora. trancado é o caso dos Incertos, em que nem o
	// tipo se conhece. temTrancado vale também para as pastas acima.
	parado, trancado, temTrancado bool
}

// arvores são índices por modelo.Chave do caminho inteiro.
type arvores struct {
	locais     map[string]*noLocal
	ordemLocal []*noLocal
	base       map[string]*item
	comBase    []*item
	remotos    map[string]*item
	ordemNuvem []*item
	porID      map[string]*item
}

// forma diz se o caminho é de um item: dentro de um espaço e sem componentes vazios.
func forma(c modelo.Caminho) bool {
	return strings.Contains(c, "/") && !strings.HasPrefix(c, "/") && !strings.HasSuffix(c, "/") && !strings.Contains(c, "//")
}

func (d *decisor) raiz(c modelo.Caminho) *item {
	nome, _, _ := strings.Cut(c, "/")
	r := d.raizes[modelo.Chave(nome)]
	if r == nil {
		r = &item{raiz: true, nome: nome, pasta: true, vivo: true, fase: pronto}
		d.raizes[modelo.Chave(nome)] = r
	}
	return r
}

// paiEm devolve a pasta de um caminho num índice, a raiz do espaço, ou o órfão, se ela é desconhecida.
func (d *decisor) paiEm(indice map[string]*item, c modelo.Caminho) *item {
	p := modelo.Pai(c)
	if !strings.Contains(p, "/") {
		return d.raiz(p)
	}
	if i := indice[modelo.Chave(p)]; i != nil && i.pasta {
		return i
	}
	return d.orfao
}

// ordenados copia e ordena. A pasta vem sempre antes do que está nela.
func ordenados[T any](v []T, chave func(T) (caminho, desempate string)) []T {
	type par struct {
		chave, caminho, desempate string
		i                         int
	}
	ps := make([]par, len(v))
	for i, x := range v {
		c, e := chave(x)
		ps[i] = par{modelo.Chave(c), c, e, i}
	}
	slices.SortFunc(ps, func(a, b par) int {
		if c := strings.Compare(a.chave, b.chave); c != 0 {
			return c
		}
		return cmp.Or(strings.Compare(a.caminho, b.caminho), strings.Compare(a.desempate, b.desempate), a.i-b.i)
	})
	r := make([]T, len(v))
	for i, p := range ps {
		r[i] = v[p.i]
	}
	return r
}

func (d *decisor) juntar(base []modelo.Base, local modelo.Varredura, remoto []modelo.Remoto) {
	base = ordenados(base, func(b modelo.Base) (string, string) { return b.Caminho, b.ID })
	remoto = ordenados(remoto, func(r modelo.Remoto) (string, string) { return r.Caminho, r.ID })
	a := &arvores{locais: make(map[string]*noLocal, len(local.Itens)), base: make(map[string]*item, len(base)),
		remotos: make(map[string]*item, len(remoto)), porID: make(map[string]*item, len(remoto))}
	d.lerNuvem(a, base, remoto)
	d.lerLocal(a, local)
	d.lerBase(a, base)
	d.parear(a)
}

func (d *decisor) lerNuvem(a *arvores, base []modelo.Base, remoto []modelo.Remoto) {
	conhecidos := make(map[string]bool, len(base))
	for _, b := range base {
		if !modelo.CaminhoIgnorado(b.Caminho) {
			conhecidos[b.ID] = true
		}
	}
	vezes := make(map[string]int, len(remoto))
	chaves := make([]string, len(remoto))
	for k, r := range remoto {
		chaves[k] = modelo.Chave(r.Caminho)
		vezes[chaves[k]]++
	}
	for k, r := range remoto {
		ignorado := modelo.CaminhoIgnorado(r.Caminho)
		// Se já era sincronizado e ganhou um nome ignorado, fica parado: não foi excluído.
		if !forma(r.Caminho) || ignorado && !conhecidos[r.ID] {
			continue
		}
		if outro := a.porID[r.ID]; outro != nil {
			outro.congelado = true
			d.avisar(r.Caminho, "a nuvem listou este item mais de uma vez")
			continue
		}
		i := &item{id: r.ID, pasta: r.Pasta, etag: r.Etag, tamRemoto: r.Tamanho}
		pai := d.paiEm(a.remotos, r.Caminho)
		i.onde[nuvem] = lugar{pai, modelo.Nome(r.Caminho)}
		nome := i.onde[nuvem].nome
		motivo := ""
		switch problema := modelo.ProblemaNoNome(nome); {
		case ignorado:
			if modelo.Ignorado(nome) {
				motivo = "na nuvem, o item ganhou um nome que o programa ignora; a cópia deste computador não acompanha mais"
			}
			i.congelado = true
		case problema != "":
			motivo = problema
		case vezes[chaves[k]] > 1:
			motivo = "há outro item na nuvem cujo nome só difere em maiúsculas"
		case pai.congelado: // o aviso já saiu na pasta
			i.congelado = true
		case pai == d.orfao || r.ID == "" || !r.Pasta && r.Etag == "":
			motivo = "a nuvem não informou tudo sobre este item"
		}
		if motivo != "" {
			i.congelado = true
			d.avisar(r.Caminho, motivo)
		}
		a.porID[r.ID] = i
		if a.remotos[chaves[k]] == nil {
			a.remotos[chaves[k]] = i
		}
		a.ordemNuvem = append(a.ordemNuvem, i)
	}
}

func (d *decisor) lerLocal(a *arvores, v modelo.Varredura) {
	for _, l := range ordenados(v.Itens, func(l modelo.Local) (string, string) { return l.Caminho, l.Hash }) {
		if !forma(l.Caminho) || modelo.CaminhoIgnorado(l.Caminho) {
			continue
		}
		chave := modelo.Chave(l.Caminho)
		if n := a.locais[chave]; n != nil {
			n.parado = true
			d.avisar(l.Caminho, "há outro item aqui cujo nome só difere em maiúsculas")
			continue
		}
		n := &noLocal{Local: l, chave: chave, pai: a.pastaLocal(modelo.Pai(l.Caminho))}
		if p := modelo.ProblemaNoNome(modelo.Nome(l.Caminho)); p != "" {
			n.parado = true
			d.avisar(l.Caminho, p)
		}
		a.locais[chave] = n
		if !l.Pasta && l.Hash == "" {
			n.trancar()
		}
	}
	for _, c := range v.Incertos {
		switch {
		case c == "" || c == ".":
			d.tudoIncerto = true
		case !strings.Contains(c, "/"):
			d.raiz(c).congelado = true
		case forma(c) && !modelo.CaminhoIgnorado(c):
			n := a.locais[modelo.Chave(c)]
			if n == nil {
				n = &noLocal{Local: modelo.Local{Caminho: c}, chave: modelo.Chave(c), pai: a.pastaLocal(modelo.Pai(c))}
				a.locais[n.chave] = n
			}
			n.trancar()
		}
	}
	for _, n := range a.locais {
		a.ordemLocal = append(a.ordemLocal, n)
		d.raiz(n.Caminho)
	}
	slices.SortFunc(a.ordemLocal, func(x, y *noLocal) int { return strings.Compare(x.chave, y.chave) })
}

func (n *noLocal) trancar() {
	n.parado, n.trancado = true, true
	for p := n; p != nil && !p.temTrancado; p = p.pai {
		p.temTrancado = true
	}
}

// pastaLocal devolve o nó de uma pasta. Se a varredura viu algo dentro dela, ela existe, mesmo
// que não tenha vindo na lista.
func (a *arvores) pastaLocal(c modelo.Caminho) *noLocal {
	if !strings.Contains(c, "/") {
		return nil
	}
	chave := modelo.Chave(c)
	n := a.locais[chave]
	if n == nil {
		n = &noLocal{Local: modelo.Local{Caminho: c, Pasta: true}, chave: chave, pai: a.pastaLocal(modelo.Pai(c))}
		a.locais[chave] = n
	} else if !n.Pasta {
		n.parado = true
	}
	return n
}

func (d *decisor) lerBase(a *arvores, base []modelo.Base) {
	vistos := make(map[string]bool, len(base))
	for len(base) > 0 {
		// A base não deveria repetir caminhos. Se repetir, vale a linha que combina com algum lado.
		chave := modelo.Chave(base[0].Caminho)
		n := 1
		for n < len(base) && modelo.Chave(base[n].Caminho) == chave {
			n++
		}
		escolhida := 0
		if n > 1 {
			escolhida = max(0, slices.IndexFunc(base[:n], func(b modelo.Base) bool {
				r, l := a.remotos[chave], a.locais[chave]
				return r != nil && r.id == b.ID || l != nil && !l.Pasta && l.Hash == b.Etag
			}))
		}
		for k, b := range base[:n] {
			if b.ID == "" || vistos[b.ID] {
				continue
			}
			vistos[b.ID] = true
			i := a.porID[b.ID]
			if k != escolhida || !forma(b.Caminho) || modelo.CaminhoIgnorado(b.Caminho) || i != nil && i.pasta != b.Pasta {
				if i == nil || !i.congelado {
					d.soltos = append(d.soltos, b.ID)
				}
				continue
			}
			if i == nil {
				i = &item{id: b.ID, pasta: b.Pasta}
			}
			i.idBase, i.noLugar = b.ID, a.locais[chave]
			i.comBase, i.etagBase, i.tamBase, i.caminhoBase = true, b.Etag, b.Tamanho, b.Caminho
			i.onde[antes] = lugar{d.paiEm(a.base, b.Caminho), modelo.Nome(b.Caminho)}
			// Se a pasta não está na base, fica sob a mais próxima que esteja, ou sob o espaço, para
			// não escapar de um congelamento que venha de cima.
			for p := b.Caminho; ; {
				if p = modelo.Pai(p); !strings.Contains(p, "/") {
					r := d.raiz(p)
					r.filhos[antes] = append(r.filhos[antes], i)
					break
				}
				if l := a.locais[modelo.Chave(p)]; l != nil && l.trancado {
					i.congelado = true
				}
				if r := a.base[modelo.Chave(p)]; r != nil {
					r.filhos[antes] = append(r.filhos[antes], i)
					break
				}
			}
			a.base[chave] = i
			a.comBase = append(a.comBase, i)
		}
		base = base[n:]
	}
}
