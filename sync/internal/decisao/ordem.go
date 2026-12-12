package decisao

import (
	"slices"
	"strings"

	"conceito-cloud/sync/internal/modelo"
)

// Fases de um item na ordenação. Pronto: ele e todas as pastas acima já estão em alvo, nos dois
// lados, e portanto com o mesmo caminho.
const (
	esperando = iota
	andando
	pronto
)

// ordenar transforma as decisões em ações. Primeiro a estrutura, de cima para baixo: pastas novas
// e movimentos, deixando cada pasta igual nos dois lados antes de entrar nela. Depois os
// conteúdos. As exclusões ficam para o fim, a não ser que o nome precise vagar antes.
//
// Cada ação já atualiza o estado simulado (onde, ocupa, comBase), e a próxima parte dele.
func (d *decisor) ordenar() {
	for l := range d.ocupa {
		d.ocupa[l] = make(map[vaga]*item, len(d.itens))
	}
	for _, i := range d.itens {
		for l := range d.ocupa {
			if i.esta(l) {
				d.ocupa[l][i.onde[l].vaga()] = i
			}
		}
		if i.comBase {
			d.porNaBase(i, i.caminhoBase)
		}
	}
	for _, id := range d.soltos {
		d.acao(modelo.Acao{Tipo: modelo.Esquecer, ID: id})
	}
	for _, i := range d.itens {
		if !i.congelado && !i.esta(aqui) && !i.esta(nuvem) && i.novo == nil {
			d.esquecer(i)
		}
	}

	var emOrdem []*item
	var visitar func(i *item)
	visitar = func(i *item) {
		for _, f := range i.filhosAlvo {
			if !f.congelado {
				d.colocar(f)
				emOrdem = append(emOrdem, f)
				visitar(f)
			}
		}
	}
	raizes := make([]*item, 0, len(d.raizes))
	for _, r := range d.raizes {
		raizes = append(raizes, r)
	}
	slices.SortFunc(raizes, func(x, y *item) int { return strings.Compare(modelo.Chave(x.nome), modelo.Chave(y.nome)) })
	for _, r := range raizes {
		visitar(r)
	}

	for _, i := range emOrdem {
		if i.faltaBaixar() {
			d.transferir(i)
		}
	}
	for _, i := range emOrdem {
		d.transferir(i)
	}
	for _, i := range d.itens {
		if d.excluivel(i) {
			d.excluir(i)
		}
	}
}

func (d *decisor) acao(a modelo.Acao) { d.plano.Acoes = append(d.plano.Acoes, a) }

func (d *decisor) por(i *item, lado int, l lugar) {
	d.tirar(i, lado)
	i.onde[lado] = l
	l.pai.filhos[lado] = append(l.pai.filhos[lado], i)
	d.ocupa[lado][l.vaga()] = i
}

func (d *decisor) tirar(i *item, lado int) {
	if i.esta(lado) && d.ocupa[lado][i.onde[lado].vaga()] == i {
		delete(d.ocupa[lado], i.onde[lado].vaga())
	}
	i.onde[lado] = lugar{}
}

// A base é simulada por caminho, como as linhas de uma tabela: mover uma pasta leva as linhas de
// dentro; esquecê-la ou registrá-la em outro lugar, não.

func (d *decisor) porNaBase(i *item, c modelo.Caminho) {
	d.tirarDaBase(i)
	i.comBase, i.caminhoBase = true, c
	k := modelo.Chave(c)
	d.linhas[k] = i
	d.linhasEm[modelo.Pai(k)] = append(d.linhasEm[modelo.Pai(k)], i)
	d.anotarBuraco(modelo.Pai(k))
}

// anotarBuraco liga uma pasta sem linha às de cima, para as linhas de dentro não se perderem: a
// base de verdade move tudo o que tem o prefixo, haja ou não a linha de cada pasta.
func (d *decisor) anotarBuraco(k string) {
	for strings.Contains(k, "/") && d.linhas[k] == nil && !d.buraco[k] {
		d.buraco[k] = true
		d.buracos[modelo.Pai(k)] = append(d.buracos[modelo.Pai(k)], k)
		k = modelo.Pai(k)
	}
}

func (d *decisor) temLinhas(k string) bool { return len(d.linhasEm[k])+len(d.buracos[k]) > 0 }

func (d *decisor) tirarDaBase(i *item) {
	if k := modelo.Chave(i.caminhoBase); d.linhas[k] == i {
		delete(d.linhas, k)
		if d.temLinhas(k) {
			d.anotarBuraco(k)
		}
	}
	i.comBase = false
}

// linhasDiretas são as linhas logo abaixo de uma chave, ou abaixo de um buraco nela.
func (d *decisor) linhasDiretas(k string) []*item {
	var r []*item
	visto := map[*item]bool{}
	for _, f := range d.linhasEm[k] {
		// linhasEm guarda também quem já saiu dali, e repete quem voltou.
		if f.comBase && !visto[f] && modelo.Pai(modelo.Chave(f.caminhoBase)) == k {
			visto[f] = true
			r = append(r, f)
		}
	}
	for _, b := range d.buracos[k] {
		if d.linhas[b] == nil {
			r = append(r, d.linhasDiretas(b)...)
		}
	}
	return r
}

// levado é onde vai parar uma linha que está dentro de de, se de for para para.
func levado(c, de, para modelo.Caminho) modelo.Caminho {
	nomes := strings.Split(c, "/")
	return para + "/" + strings.Join(nomes[strings.Count(de, "/")+1:], "/")
}

func (d *decisor) moverNaBase(i *item, para modelo.Caminho) {
	de := i.caminhoBase
	dentro := d.linhasDiretas(modelo.Chave(de))
	d.porNaBase(i, para)
	for _, f := range dentro {
		d.moverNaBase(f, levado(f.caminhoBase, de, para))
	}
}

// vagarBase abre espaço na base para i, e o que for com ele, em c.
func (d *decisor) vagarBase(i *item, c modelo.Caminho) {
	if i.comBase && modelo.Chave(c) == modelo.Chave(i.caminhoBase) {
		return
	}
	if i.velho != nil {
		d.esquecer(i.velho)
	}
	if o := d.linhas[modelo.Chave(c)]; o != nil && o != i {
		d.despejar(o)
	}
	if i.comBase && d.temLinhas(modelo.Chave(c)) {
		for _, f := range d.linhasDiretas(modelo.Chave(i.caminhoBase)) {
			d.vagarBase(f, levado(f.caminhoBase, i.caminhoBase, c))
		}
	}
}

// despejar tira um item do caminho que ele ocupa na base.
func (d *decisor) despejar(o *item) {
	c := o.caminhoBase
	if o.vivo && !o.congelado && o.fase == esperando && o.alvo.pai.fase == pronto {
		d.colocar(o)
	}
	switch {
	case !o.comBase || o.caminhoBase != c:
	case o.fase == pronto && !o.pasta && o.esta(aqui) && o.esta(nuvem) && o.hash != o.etag:
		d.transferir(o) // já está no lugar novo nos dois lados; só falta o conteúdo
	case !o.esta(aqui) && !o.esta(nuvem), // a nuvem recriou o item com outro ID
		o.congelado || o.preso || o.vivo && (!o.esta(aqui) || !o.esta(nuvem) || o.onde[aqui] == o.onde[nuvem]):
		// Se o plano parar aqui, sem a base o item é decidido do mesmo jeito ou com mais cautela (no
		// pior caso, uma cópia de conflito a mais).
		d.esquecer(o)
	case d.excluivel(o):
		d.excluir(o)
	default:
		d.provisorio(o, o.lado())
	}
}

// provisorio tira o item do lugar por um momento: numa troca de nomes, ou numa pasta que some mas
// ainda guarda algo que vai sair dela. Não pode ser um nome ignorado: se o plano parar aqui, o
// próximo tem de ver o item.
func (d *decisor) provisorio(o *item, lado int) {
	de := o.onde[lado]
	d.mover(o, lado, lugar{de.pai, d.nomeLivre(de, o.pasta, "movendo")})
}

// colocar leva o item ao alvo nos dois lados. O pai já está pronto.
func (d *decisor) colocar(i *item) {
	if i.fase != esperando {
		return
	}
	i.fase = andando
	igual := i.pasta || i.hash == i.etag
	if i.esta(aqui) && i.esta(nuvem) && !i.comBase && igual {
		d.registrar(i) // antes de mover: assim o movimento é de um item que a base conhece
	}
	if i.esta(aqui) && i.esta(nuvem) {
		// Vagar um nome para um lado pode dar a este item um nome provisório no outro.
		for i.onde[aqui] != i.alvo || i.onde[nuvem] != i.alvo {
			d.levar(i, aqui)
			d.levar(i, nuvem)
		}
	}
	switch {
	case i.esta(aqui):
		d.levar(i, aqui)
	case i.pasta:
		d.liberar(i, aqui)
		d.vagarBase(i, d.caminhoAlvo(i))
		d.acao(modelo.Acao{Tipo: modelo.CriarPastaLocal, ID: i.id, Caminho: d.caminhoAlvo(i), Pasta: true})
		d.por(i, aqui, i.alvo)
		d.porNaBase(i, d.caminhoAlvo(i))
	}
	switch {
	case i.esta(nuvem):
		d.levar(i, nuvem)
	case i.pasta:
		d.esquecer(i) // o ID antigo não existe mais
		d.liberar(i, nuvem)
		d.vagarBase(i, d.caminhoAlvo(i))
		d.acao(modelo.Acao{Tipo: modelo.CriarPastaRemota, Caminho: d.caminhoAlvo(i), Pasta: true})
		d.por(i, nuvem, i.alvo)
		d.porNaBase(i, d.caminhoAlvo(i))
	}
	if i.esta(aqui) && i.esta(nuvem) && igual && (!i.comBase || i.etagBase != i.etag || i.caminhoBase != d.caminhoAlvo(i)) {
		d.registrar(i)
	}
	i.fase = pronto
}

func (d *decisor) levar(i *item, lado int) {
	if i.onde[lado] == i.alvo {
		return
	}
	d.liberar(i, lado)
	d.vagarBase(i, d.caminhoAlvo(i))
	if i.onde[lado] != i.alvo { // liberar pode ter mexido em i, mas nunca até o alvo
		d.mover(i, lado, i.alvo)
	}
}

func (d *decisor) mover(i *item, lado int, l lugar) {
	if !i.esta(nuvem) && i.vivo {
		d.esquecer(i)
	}
	a := modelo.Acao{ID: i.id, Caminho: d.caminho(i, lado), Destino: d.caminho(l.pai, lado) + "/" + l.nome, Pasta: i.pasta}
	switch {
	case lado == nuvem:
		a.Tipo, a.Etag, a.Tamanho = modelo.MoverRemoto, i.etag, i.tamRemoto
	case i.esta(nuvem) || i.comBase:
		a.Tipo, a.Hash, a.Tamanho = modelo.MoverLocal, i.hash, i.tamLocal
	default:
		a.Tipo, a.ID, a.Hash, a.Tamanho = modelo.SepararConflito, "", i.hash, i.tamLocal
	}
	d.acao(a)
	d.por(i, lado, l)
	if i.comBase {
		d.moverNaBase(i, a.Destino)
	}
}

// liberar desocupa o alvo de i num lado.
func (d *decisor) liberar(i *item, lado int) {
	v := i.alvo.vaga()
	if o := d.ocupa[lado][v]; o != nil && o != i && o.vivo && o.fase == esperando && o.alvo.pai.fase == pronto {
		d.colocar(o)
	}
	switch o := d.ocupa[lado][v]; {
	case o == nil || o == i:
	case d.excluivel(o):
		d.excluir(o)
	default:
		d.provisorio(o, lado)
	}
}

func (d *decisor) caminhoAlvo(i *item) modelo.Caminho {
	return d.caminho(i.alvo.pai, aqui) + "/" + i.alvo.nome
}

func (d *decisor) esquecer(i *item) {
	if i.comBase {
		d.acao(modelo.Acao{Tipo: modelo.Esquecer, ID: i.id, Caminho: i.caminhoBase, Pasta: i.pasta})
		d.tirarDaBase(i)
	}
}

// registrar usa o caminho daqui: se os lados só diferem em maiúsculas, o movimento vem depois.
func (d *decisor) registrar(i *item) {
	d.vagarBase(i, d.caminho(i, aqui))
	d.acao(modelo.Acao{Tipo: modelo.Registrar, ID: i.id, Caminho: d.caminho(i, aqui), Pasta: i.pasta, Etag: i.etag, Hash: i.hash, Tamanho: i.tamLocal})
	i.etagBase = i.etag
	d.porNaBase(i, d.caminho(i, aqui))
}

func (i *item) faltaBaixar() bool {
	return !i.pasta && i.esta(nuvem) && (!i.esta(aqui) || i.hash != i.etag && i.hash == i.etagBase)
}

// transferir iguala o conteúdo, se ainda não for igual.
func (d *decisor) transferir(i *item) {
	switch {
	case i.faltaBaixar():
		d.baixar(i)
	case !i.pasta && i.esta(aqui) && i.hash != i.etag:
		d.enviar(i)
	}
}

func (d *decisor) baixar(i *item) {
	if !i.esta(aqui) {
		d.liberar(i, aqui)
	}
	d.vagarBase(i, d.caminhoAlvo(i))
	d.acao(modelo.Acao{Tipo: modelo.Baixar, ID: i.id, Caminho: d.caminhoAlvo(i), Etag: i.etag, Hash: i.hash, Tamanho: i.tamRemoto})
	i.hash, i.tamLocal, i.etagBase = i.etag, i.tamRemoto, i.etag
	d.por(i, aqui, i.alvo)
	d.porNaBase(i, d.caminhoAlvo(i))
}

func (d *decisor) enviar(i *item) {
	if !i.esta(nuvem) {
		d.esquecer(i)
		i.id = ""
		d.liberar(i, nuvem)
	}
	d.vagarBase(i, d.caminhoAlvo(i))
	d.acao(modelo.Acao{Tipo: modelo.Enviar, ID: i.id, Caminho: d.caminhoAlvo(i), Etag: i.etag, Hash: i.hash, Tamanho: i.tamLocal})
	i.etag, i.tamRemoto, i.etagBase = i.hash, i.tamLocal, i.hash
	d.por(i, nuvem, i.alvo)
	d.porNaBase(i, d.caminhoAlvo(i))
}

// excluivel: o item não deve existir, está em um lado só e não guarda nada que deva ficar.
func (d *decisor) excluivel(i *item) bool {
	if i.vivo || i.raiz || i.congelado || i.preso || !i.comBase || i.esta(aqui) == i.esta(nuvem) {
		return false
	}
	lado := i.lado()
	return !slices.ContainsFunc(i.filhos[lado], func(f *item) bool { return f.onde[lado].pai == i && !d.excluivel(f) })
}

func (i *item) lado() int {
	if i.esta(aqui) {
		return aqui
	}
	return nuvem
}

func (d *decisor) excluir(i *item) {
	lado := i.lado()
	for _, f := range i.filhos[lado] {
		if f.onde[lado].pai == i {
			d.excluir(f)
		}
	}
	a := modelo.Acao{Tipo: modelo.ExcluirLocal, ID: i.id, Caminho: d.caminho(i, lado), Pasta: i.pasta, Hash: i.hash, Tamanho: i.tamLocal}
	if lado == nuvem {
		a.Tipo, a.Hash, a.Etag, a.Tamanho = modelo.ExcluirRemoto, "", i.etag, i.tamRemoto
	}
	d.acao(a)
	d.tirar(i, lado)
	d.tirarDaBase(i)
}
