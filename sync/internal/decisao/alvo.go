package decisao

import (
	"cmp"
	"slices"
	"strings"

	"conceito-cloud/sync/internal/modelo"
)

// decidir preenche vivo e alvo de cada item: se e onde ele deve ficar, nos dois lados.
func (d *decisor) decidir() {
	for _, i := range d.itens {
		for _, l := range i.onde {
			if l.pai != nil {
				d.ocupado[l.vaga()] = true
			}
		}
	}
	for _, r := range d.raizes {
		r.congelado = r.congelado || d.tudoIncerto
	}
	d.espalhar()

	for _, i := range d.itens {
		if !i.congelado {
			i.alvo = i.destino()
		}
	}
	d.desfazerCiclos()
	for _, i := range d.itens {
		if !i.congelado && !i.vivo && i.sobrevive() {
			// Uma pasta excluída volta a existir se algo dentro dela sobreviveu.
			for p := i; !p.vivo; p = p.alvo.pai {
				p.vivo = true
			}
		}
	}
	d.resolverNomes()
	for _, i := range d.itens {
		if i.vivo && !i.congelado {
			i.alvo.pai.filhosAlvo = append(i.alvo.pai.filhosAlvo, i)
			// Mudar uma pasta de lugar mexeria no que está incerto dentro dela.
			if i.temTrancado && i.alvo != i.onde[aqui] {
				i.congelado = true
			}
		}
	}
	d.espalhar()
	d.separarConflitos()

	for _, i := range d.itens {
		slices.SortFunc(i.filhosAlvo, porNome)
	}
	for _, r := range d.raizes {
		slices.SortFunc(r.filhosAlvo, porNome)
	}
}

func porNome(x, y *item) int {
	return cmp.Or(strings.Compare(modelo.Chave(x.alvo.nome), modelo.Chave(y.alvo.nome)), strings.Compare(x.alvo.nome, y.alvo.nome))
}

// destino é o lugar do item: o de quem o moveu desde a base ou, se os dois moveram, o da nuvem.
func (i *item) destino() lugar {
	l, n, b := i.onde[aqui], i.onde[nuvem], i.onde[antes]
	if b.pai != nil && b.pai.novo != nil {
		b.pai = b.pai.novo
	}
	if l.pai == nil || n.pai != nil && n != b {
		return n
	}
	return l
}

// sobrevive diz se o item, por si só, deve existir. Uma pasta que sumiu de um lado depende do que
// há dentro dela.
func (i *item) sobrevive() bool {
	switch l, n := i.esta(aqui), i.esta(nuvem); {
	case l && n:
		return true
	case !l && !n:
		return false
	case !i.comBase:
		return true // novo
	case i.pasta:
		return false
	case l:
		return i.hash != i.etagBase
	default:
		return i.etag != i.etagBase
	}
}

// desfazerCiclos trata "A entrou em B" aqui e "B entrou em A" na nuvem. O movimento daqui é
// desfeito. Na nuvem não há ciclo, então sempre resta o que desfazer até acabar.
func (d *decisor) desfazerCiclos() {
	for {
		achou := false
		marca := make(map[*item]int, len(d.itens))
		for n, i := range d.itens {
			p := i
			for p != nil && p.alvo.pai != nil && marca[p] == 0 {
				marca[p] = n + 1
				p = p.alvo.pai
			}
			if p == nil || p.alvo.pai == nil || marca[p] != n+1 {
				continue
			}
			for q := p; ; {
				proximo := q.alvo.pai
				if q.esta(nuvem) && q.alvo != q.onde[nuvem] {
					q.alvo = q.onde[nuvem]
					achou = true
				}
				if q = proximo; q == p {
					break
				}
			}
		}
		if !achou {
			return
		}
	}
}

// resolverNomes dá nome de conflito ao item daqui que quer o lugar de um da nuvem.
func (d *decisor) resolverNomes() {
	d.porAlvo = make(map[vaga]*item, len(d.itens))
	for _, i := range d.itens {
		if !i.vivo || i.congelado {
			continue
		}
		v := i.alvo.vaga()
		outro := d.porAlvo[v]
		if outro == nil {
			d.porAlvo[v] = i
			continue
		}
		fica, cede := outro, i
		if i.onde[nuvem].vaga() == v {
			fica, cede = i, outro
		}
		d.porAlvo[v] = fica
		fica.perdedor = cede
		cede.alvo.nome = d.nomeDeConflito(cede.alvo, cede.pasta)
		d.porAlvo[cede.alvo.vaga()] = cede
	}
}

// espalhar leva o congelamento adiante: ao que está dentro, em qualquer das árvores; a quem
// precisaria do lugar de um congelado; e às pastas que seriam excluídas com um congelado dentro,
// que ficam presas.
func (d *decisor) espalhar() {
	var fila []*item
	for _, i := range d.itens {
		if i.congelado {
			fila = append(fila, i)
		}
	}
	for _, r := range d.raizes {
		if r.congelado {
			fila = append(fila, r)
		}
	}
	congelar := func(i *item) {
		if i != nil && !i.congelado {
			i.congelado = true
			fila = append(fila, i)
		}
	}
	disputar := func(i *item) {
		for _, l := range i.onde {
			if o := d.porAlvo[l.vaga()]; l.pai != nil && o != i {
				congelar(o)
			}
		}
	}
	for len(fila) > 0 {
		i := fila[len(fila)-1]
		fila = fila[:len(fila)-1]
		for _, filhos := range [][]*item{i.filhos[aqui], i.filhos[nuvem], i.filhos[antes], i.filhosAlvo, {i.perdedor, i.velho, i.novo}} {
			for _, f := range filhos {
				congelar(f)
			}
		}
		if d.porAlvo == nil {
			continue // primeira passada: ainda não se sabe quem vai para onde
		}
		disputar(i)
		acima := []*item{i.onde[aqui].pai, i.onde[nuvem].pai}
		for len(acima) > 0 {
			p := acima[len(acima)-1]
			acima = acima[:len(acima)-1]
			if p == nil || p.raiz || p.vivo || p.congelado || p.preso {
				continue
			}
			p.preso = true
			disputar(p)
			acima = append(acima, p.onde[aqui].pai, p.onde[nuvem].pai)
		}
	}
}

// separarConflitos divide em dois o arquivo que mudou dos dois lados: o original fica com a versão
// da nuvem, e a daqui vira um item novo.
func (d *decisor) separarConflitos() {
	for _, i := range d.itens {
		if !i.vivo || i.congelado || i.pasta || !i.esta(aqui) || !i.esta(nuvem) || i.hash == i.etag || i.hash == i.etagBase || i.etag == i.etagBase {
			continue
		}
		c := &item{hash: i.hash, tamLocal: i.tamLocal, vivo: true}
		c.alvo = lugar{i.alvo.pai, d.nomeDeConflito(i.alvo, false)}
		c.alvo.pai.filhosAlvo = append(c.alvo.pai.filhosAlvo, c)
		c.onde[aqui] = i.onde[aqui]
		c.onde[aqui].pai.filhos[aqui] = append(c.onde[aqui].pai.filhos[aqui], c)
		i.onde[aqui], i.hash = lugar{}, ""
		d.itens = append(d.itens, c)
	}
}
