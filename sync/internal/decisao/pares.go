package decisao

import (
	"cmp"
	"slices"
	"strings"

	"conceito-cloud/sync/internal/modelo"
)

func par(i *item, n *noLocal) { i.no, n.dono = n, i }

func (n *noLocal) nome() string { return modelo.Nome(n.Caminho) }

// serve diz se o nó está livre e pode ser o item. De um trancado não se conhece nem o tipo.
func (n *noLocal) serve(i *item) bool {
	return n != nil && n.dono == nil && (n.trancado || n.Pasta == i.pasta)
}

// dentroDe acha um nome na pasta local que corresponde a pai.
func (a *arvores) dentroDe(pai *item, nome string) *noLocal {
	switch {
	case pai.raiz:
		return a.locais[modelo.Chave(pai.nome)+"/"+modelo.Chave(nome)]
	case pai.no != nil:
		return a.locais[pai.no.chave+"/"+modelo.Chave(nome)]
	}
	return nil
}

// parear descobre que item da base ou da nuvem é cada item daqui, da pista mais forte à mais
// fraca. O que sobrar sem par é novo (aqui ou lá) ou foi excluído.
func (d *decisor) parear(a *arvores) {
	// Os dois lados já estão iguais num lugar novo: sobrou de um ciclo interrompido, ou a pessoa fez
	// o mesmo movimento nos dois. Só se o lugar antigo não tiver mais o conteúdo.
	for _, i := range a.ordemNuvem {
		if i.pasta || !i.comBase || i.congelado {
			continue
		}
		n := a.locais[modelo.Chave(d.caminho(i, nuvem))]
		v := i.noLugar
		if n != v && n.serve(i) && n.Hash == i.etag && (v == nil || v.Hash != i.etagBase) {
			par(i, n)
		}
	}
	d.parearPastasTrocadas(a)
	for _, i := range a.comBase {
		if n := i.noLugar; i.no == nil && n.serve(i) {
			par(i, n)
		}
	}
	for _, i := range a.ordemNuvem {
		if !i.comBase || i.no != nil || i.congelado {
			continue
		}
		n := a.dentroDe(i.onde[nuvem].pai, i.onde[nuvem].nome)
		if n.serve(i) && !n.trancado && (i.pasta || n.Hash == i.etag || n.Hash == i.etagBase) {
			par(i, n)
			a.descer(i)
		}
	}
	d.parearPastasMovidas(a)
	// Arquivos movidos: mesmo conteúdo, e só quando não há dois candidatos. Um arquivo vazio é igual
	// a qualquer outro, então o nome também tem de bater.
	d.porConteudo(a, func(nome string, _ *item, _ int64) (any, bool) { return nome, true }, par)
	d.porConteudo(a, func(_ string, pai *item, tam int64) (any, bool) { return pai, tam > 0 && pai != nil }, par)
	d.porConteudo(a, func(_ string, _ *item, tam int64) (any, bool) { return nil, tam > 0 }, par)

	// Presente nos dois lados, no mesmo lugar. Os pais vêm antes, então uma árvore inteira se
	// resolve numa passada.
	for _, i := range a.ordemNuvem {
		if i.no != nil || i.congelado {
			continue
		}
		n := a.dentroDe(i.onde[nuvem].pai, i.onde[nuvem].nome)
		if n == nil || n.parado || n.Pasta != i.pasta {
			continue
		}
		if n.dono == nil {
			par(i, n)
			a.descer(i)
			continue
		}
		// A nuvem recriou o item com outro ID (excluir e enviar de novo, por exemplo).
		v := n.dono
		noLugar := n.chave == modelo.Chave(v.caminhoBase) && n.nome() == i.onde[nuvem].nome
		if v.esta(nuvem) || i.comBase || !i.pasta && !noLugar && n.Hash == v.etagBase {
			continue // ou é outro item, ou foi só excluído lá, e o novo vem em seguida
		}
		v.no = nil
		par(i, n)
		i.velho, v.novo = v, i
		if noLugar {
			i.etagBase = v.etagBase
		}
	}

	d.itens = append(d.itens, a.ordemNuvem...)
	for _, i := range a.comBase {
		if !i.esta(nuvem) {
			d.itens = append(d.itens, i)
		}
	}
	for _, n := range a.ordemLocal {
		if n.dono == nil {
			par(&item{pasta: n.Pasta}, n)
			d.itens = append(d.itens, n.dono)
		}
		i, pai := n.dono, d.raiz(n.Caminho)
		if n.pai != nil {
			pai = n.pai.dono // já tem: a pasta vem antes
		}
		i.onde[aqui] = lugar{pai, n.nome()}
		pai.filhos[aqui] = append(pai.filhos[aqui], i)
		i.hash, i.tamLocal, i.temTrancado = n.Hash, n.Tamanho, n.temTrancado
		i.congelado = i.congelado || n.parado
	}
	for _, i := range a.ordemNuvem {
		pai := i.onde[nuvem].pai
		pai.filhos[nuvem] = append(pai.filhos[nuvem], i)
	}
	d.suspeitarDosTrancados(a)
}

// descer pareia pelo nome o que havia dentro de uma pasta que mudou de lugar. Assim um arquivo
// movido com a pasta e editado no mesmo ciclo continua sendo ele.
func (a *arvores) descer(pasta *item) {
	for _, f := range pasta.filhos[antes] {
		if f.no != nil || f.onde[antes].pai != pasta {
			continue
		}
		if n := a.dentroDe(pasta, f.onde[antes].nome); n.serve(f) {
			par(f, n)
			a.descer(f)
		}
	}
}

type conteudo struct {
	hash  string
	tam   int64
	extra any
}

// porConteudo junta arquivo sumido e arquivo novo de mesmo conteúdo, quando há exatamente um de
// cada com aquela chave. extra diz o que mais precisa bater, e se o arquivo entra na conta.
func (d *decisor) porConteudo(a *arvores, extra func(nome string, pai *item, tam int64) (any, bool), achou func(*item, *noLocal)) {
	type dupla struct {
		i      *item
		n      *noLocal
		is, ns int
	}
	grupos := map[conteudo]*dupla{}
	var ordem []*dupla
	for _, i := range a.comBase {
		if i.no != nil || i.pasta {
			continue
		}
		x, ok := extra(modelo.Chave(i.onde[antes].nome), i.onde[antes].pai, i.tamBase)
		if !ok {
			continue
		}
		c := conteudo{i.etagBase, i.tamBase, x}
		g := grupos[c]
		if g == nil {
			g = &dupla{i: i}
			grupos[c] = g
			ordem = append(ordem, g)
		}
		g.is++
	}
	if len(grupos) == 0 {
		return
	}
	for _, n := range a.ordemLocal {
		if n.dono != nil || n.Pasta || n.trancado {
			continue
		}
		pai := d.raiz(n.Caminho)
		if n.pai != nil {
			pai = n.pai.dono
		}
		x, ok := extra(modelo.Chave(n.nome()), pai, n.Tamanho)
		if !ok {
			continue
		}
		if g := grupos[conteudo{n.Hash, n.Tamanho, x}]; g != nil {
			g.n = n
			g.ns++
		}
	}
	for _, g := range ordem {
		if g.is == 1 && g.ns == 1 {
			achou(g.i, g.n)
		}
	}
}

// mudanca é a suspeita de que uma pasta da base é agora esta outra daqui.
type mudanca struct {
	de   *item
	para *noLocal
}

// maisVotadas ordena: vence quem levou mais arquivos; no empate, a pasta de cima e depois a ordem
// alfabética.
func maisVotadas(ms []mudanca, votos map[mudanca]int) {
	slices.SortFunc(ms, func(x, y mudanca) int {
		return cmp.Or(
			votos[y]-votos[x],
			strings.Count(x.de.caminhoBase, "/")-strings.Count(y.de.caminhoBase, "/"),
			strings.Compare(modelo.Chave(x.de.caminhoBase), modelo.Chave(y.de.caminhoBase)),
			strings.Compare(x.para.chave, y.para.chave),
		)
	})
}

// parearPastasTrocadas reconhece a pasta que mudou de nome aqui mesmo havendo outra no lugar antigo:
// a pessoa criou uma nova com aquele nome, ou trocou duas de nome. Como o caminho é uma pista
// forte, só vale se nenhum conteúdo ficou no lugar e a maioria foi junta para a mesma pasta.
func (d *decisor) parearPastasTrocadas(a *arvores) {
	saiu := map[*item]bool{}
	for _, i := range a.comBase {
		if n := i.noLugar; !i.pasta && i.tamBase > 0 && (n == nil || n.Hash != i.etagBase) {
			saiu[i] = true
		}
	}
	if len(saiu) == 0 {
		return
	}
	// Onde está cada conteúdo, contando só o que não se repete. O nome desempata.
	type quem struct {
		n      *noLocal
		is, ns int
	}
	type pista struct{ hash, nome string }
	conta := make(map[pista]quem, 2*len(a.comBase))
	chaves := func(hash, nome string) [2]pista { return [2]pista{{hash, "/" + modelo.Chave(nome)}, {hash, ""}} }
	for _, i := range a.comBase {
		if !i.pasta && i.tamBase > 0 {
			for _, c := range chaves(i.etagBase, i.onde[antes].nome) {
				q := conta[c]
				q.is++
				conta[c] = q
			}
		}
	}
	for _, n := range a.ordemLocal {
		if !n.Pasta && !n.trancado && n.Tamanho > 0 {
			for _, c := range chaves(n.Hash, n.nome()) {
				if q, ok := conta[c]; ok {
					q.n = n
					q.ns++
					conta[c] = q
				}
			}
		}
	}

	votos, pistas, ficou := map[mudanca]int{}, map[*item]int{}, map[*item]bool{}
	ramo, varios := map[mudanca]*item{}, map[mudanca]bool{} // se saiu mais de um item direto da pasta
	var ordem []mudanca
	for _, i := range a.comBase {
		if i.pasta || i.tamBase == 0 {
			continue
		}
		cs := chaves(i.etagBase, i.onde[antes].nome)
		var foi *noLocal
		if saiu[i] {
			for _, c := range cs {
				if q := conta[c]; foi == nil && q.is == 1 && q.ns == 1 {
					foi = q.n
				}
			}
		}
		if foi == nil && i.noLugar == nil {
			continue // excluído, ou levado e editado: não diz nada
		}
		// Um conteúdo repetido pode ter vindo de outra pasta, e então não prova que esta ficou.
		aindaLa := !saiu[i] && conta[cs[1]].is == 1
		for p := i.onde[antes].pai; !p.raiz; p = p.onde[antes].pai {
			pistas[p]++
			ficou[p] = ficou[p] || aindaLa
		}
		if foi == nil {
			continue
		}
		nomeDe, nomePara, filho := "", "", i
		for de, para := i.onde[antes].pai, foi.pai; !de.raiz && para != nil && nomeDe == nomePara; de, para = de.onde[antes].pai, para.pai {
			if para == de.noLugar {
				for ; !de.raiz; de = de.onde[antes].pai {
					ficou[de] = true // só mudou de nome dentro da mesma pasta
				}
				break
			}
			m := mudanca{de, para}
			if votos[m] == 0 {
				ordem = append(ordem, m)
				ramo[m] = filho
			}
			votos[m]++
			varios[m] = varios[m] || ramo[m] != filho
			nomeDe, nomePara, filho = modelo.Chave(de.onde[antes].nome), modelo.Chave(para.nome()), de
		}
	}

	maisVotadas(ordem, votos)
	vai, vem := map[*item]*noLocal{}, map[*noLocal]*item{}
	for _, m := range ordem {
		if n := m.de.noLugar; n != nil && n.temTrancado {
			continue
		}
		if !ficou[m.de] && 2*votos[m] > pistas[m.de] && !m.para.temTrancado && m.para.Pasta && vem[m.para] == nil {
			vai[m.de], vem[m.para] = m.para, m.de
		}
	}
	// O lugar de destino tem de estar livre, ou ser de uma pasta que também saiu.
	ocupante := func(n *noLocal) *item {
		if o := a.base[n.chave]; o != nil && o.pasta {
			return o
		}
		return nil
	}
	for _, m := range ordem {
		for p := m.de; p != nil && vai[p] != nil; {
			if o := ocupante(vai[p]); o == nil || vai[o] != nil {
				break
			}
			delete(vem, vai[p])
			delete(vai, p)
			p = vem[p.noLugar] // quem contava com o lugar dela
		}
	}
	var trocadas []*item
	for _, m := range ordem {
		n := m.de.noLugar
		if vai[m.de] != m.para || n == nil || !n.Pasta {
			continue // sem outra no lugar, parearPastasMovidas resolve
		}
		// Se só uma coisa saiu dela, e ninguém precisa do lugar, é mais simples mover essa coisa.
		if !varios[m] && ocupante(m.para) == nil && vem[n] == nil {
			continue
		}
		par(m.de, m.para)
		trocadas = append(trocadas, m.de)
	}
	for _, p := range trocadas {
		a.descer(p)
	}
}

// parearPastasMovidas reconhece uma pasta que sumiu numa pasta nova pelos arquivos que foram
// junto. Mover uma pasta vira uma ação só, e não uma por arquivo.
func (d *decisor) parearPastasMovidas(a *arvores) {
	votos := map[mudanca]int{}
	var ordem []mudanca
	votaram := map[*item]bool{}
	votar := func(i *item, n *noLocal) {
		if votaram[i] {
			return
		}
		votaram[i] = true
		nomeDe, nomePara := "", ""
		for de, para := i.onde[antes].pai, n.pai; ; de, para = de.onde[antes].pai, para.pai {
			// Um nível acima só conta se o de baixo não mudou de nome.
			if nomeDe != nomePara || de.raiz || para == nil || de.no != nil || !para.serve(de) || para.trancado {
				return
			}
			m := mudanca{de, para}
			if votos[m] == 0 {
				ordem = append(ordem, m)
			}
			votos[m]++
			nomeDe, nomePara = modelo.Chave(de.onde[antes].nome), modelo.Chave(para.nome())
		}
	}
	d.porConteudo(a, func(nome string, _ *item, _ int64) (any, bool) { return nome, true }, votar)
	d.porConteudo(a, func(_ string, _ *item, tam int64) (any, bool) { return nil, tam > 0 }, votar)
	maisVotadas(ordem, votos)
	for _, m := range ordem {
		if m.de.no == nil && m.para.dono == nil {
			par(m.de, m.para)
			a.descer(m.de)
		}
	}
}

// suspeitarDosTrancados congela o que sumiu daqui e pode ser um Incerto que a base não conhece:
// renomear um documento e abri-lo em seguida deixa exatamente esse rastro.
func (d *decisor) suspeitarDosTrancados(a *arvores) {
	nomes, pastas := map[string]bool{}, map[*item]bool{}
	for _, n := range a.ordemLocal {
		if n.trancado && !n.dono.comBase {
			nomes[modelo.Chave(n.nome())] = true
			pastas[n.dono.onde[aqui].pai] = true
		}
	}
	for _, i := range a.comBase {
		if !i.esta(aqui) && (nomes[modelo.Chave(i.onde[antes].nome)] || pastas[i.onde[antes].pai]) {
			i.congelado = true
		}
		// Ou está, no lugar dele, outra pasta com um Incerto dentro: pode ter vindo deste item.
		for _, n := range []*noLocal{i.noLugar, a.dentroDe(i.onde[antes].pai, i.onde[antes].nome)} {
			if !i.esta(aqui) && n != nil && (n.trancado || i.pasta && n.temTrancado) {
				i.congelado = true
			}
		}
	}
}
