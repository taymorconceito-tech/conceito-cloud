package decisao

import (
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

// Para rodar mais: go test ./internal/decisao -run Aleatorio -cenarios 100000 -semente 7
var (
	cenarios = flag.Int("cenarios", 6000, "quantos cenários aleatórios rodar")
	semente  = flag.Uint64("semente", 20261211, "primeira semente; cada cenário usa a seguinte")
)

var opTeste = Opcoes{Usuario: "Ana", Agora: time.Date(2026, 12, 11, 14, 30, 0, 0, time.UTC)}

// nó de uma árvore do simulador. O conteúdo faz as vezes do próprio hash.
type noSim struct {
	id       string
	caminho  string
	pasta    bool
	conteudo string
}

// arvoreSim guarda por modelo.Chave e recusa tudo o que um disco ou a nuvem recusaria.
type arvoreSim map[string]*noSim

func (a arvoreSim) em(c string) *noSim { return a[modelo.Chave(c)] }

func (a arvoreSim) porID(id string) *noSim {
	for _, n := range a {
		if n.id == id {
			return n
		}
	}
	return nil
}

func (a arvoreSim) temPai(c string) error {
	p := modelo.Pai(c)
	if !strings.Contains(p, "/") {
		return nil
	}
	if n := a.em(p); n == nil || !n.pasta {
		return fmt.Errorf("o pai de %q não existe", c)
	}
	return nil
}

func (a arvoreSim) criar(n noSim) error {
	if a.em(n.caminho) != nil {
		return fmt.Errorf("%q já existe", n.caminho)
	}
	if p := modelo.ProblemaNoNome(modelo.Nome(n.caminho)); p != "" {
		return fmt.Errorf("%q: %s", n.caminho, p)
	}
	if err := a.temPai(n.caminho); err != nil {
		return err
	}
	n.caminho = a.comoNoDisco(n.caminho)
	a[modelo.Chave(n.caminho)] = &n
	return nil
}

// comoNoDisco escreve a pasta como ela já existe: criar em "p" o que vai para "P" não a renomeia.
func (a arvoreSim) comoNoDisco(c string) string {
	if n := a.em(modelo.Pai(c)); n != nil {
		return n.caminho + "/" + modelo.Nome(c)
	}
	return c
}

func (a arvoreSim) dentro(c string) []*noSim {
	var r []*noSim
	for _, n := range a {
		if modelo.Dentro(n.caminho, c) {
			r = append(r, n)
		}
	}
	slices.SortFunc(r, func(x, y *noSim) int { return strings.Compare(x.caminho, y.caminho) })
	return r
}

func (a arvoreSim) mover(de, para string) error {
	n := a.em(de)
	if n == nil {
		return fmt.Errorf("%q não existe", de)
	}
	if o := a.em(para); o != nil && o != n {
		return fmt.Errorf("%q já existe", para)
	}
	if modelo.Dentro(para, de) {
		return fmt.Errorf("%q para dentro de si", de)
	}
	if err := a.temPai(para); err != nil {
		return err
	}
	para = a.comoNoDisco(para)
	mexidos := append(a.dentro(de), n)
	for _, m := range mexidos {
		delete(a, modelo.Chave(m.caminho))
	}
	for _, m := range mexidos {
		m.caminho = para + m.caminho[len(de):]
		a[modelo.Chave(m.caminho)] = m
	}
	return nil
}

func (a arvoreSim) String() string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(a)) {
		n := a[k]
		fmt.Fprintf(&b, "    %s pasta=%v conteudo=%q id=%s\n", n.caminho, n.pasta, n.conteudo, n.id)
	}
	return b.String()
}

type simulador struct {
	local, nuvem arvoreSim
	base         map[string]modelo.Base
	proximoID    int
	incertos     []string
	// descuidado: executor que não confere se o item da nuvem está mesmo no caminho da ação.
	descuidado bool
	// nomesRuins: na nuvem aparecem nomes inválidos no Windows e ignorados. Aí os lados não ficam
	// iguais, mas nada pode sumir nem falhar.
	nomesRuins bool
	// semBase: o programa morre no meio da ação. Depois de agir e antes de gravar na base ou, nas
	// exclusões, o contrário: elas esquecem o item antes, para que o pior caso seja ele voltar.
	semBase bool
	// emVersao é o que um envio substituiu sem que a base soubesse. Se a pessoa ainda mexer nesse
	// conteúdo antes do ciclo seguinte, a nuvem parece tê-lo editado, e nada nas três árvores diz o
	// contrário. Só nesse caso basta ele estar nas versões guardadas pela nuvem.
	emVersao map[string]bool
	// naNuvem é tudo o que a nuvem já teve: ela guarda versões e lixeira.
	naNuvem          map[string]bool
	lixeira          []string
	lixeiraLocal     []string
	diario           []string
	removido         map[string]bool // conteúdo que a pessoa excluiu ou sobrescreveu
	excluido, mexido map[string]bool
	proximoConteudo  int
}

func novoSimulador() *simulador {
	return &simulador{local: arvoreSim{}, nuvem: arvoreSim{}, base: map[string]modelo.Base{}, naNuvem: map[string]bool{}, emVersao: map[string]bool{},
		removido: map[string]bool{}, excluido: map[string]bool{}, mexido: map[string]bool{}}
}

func (s *simulador) anotar(f string, a ...any) { s.diario = append(s.diario, fmt.Sprintf(f, a...)) }

func (s *simulador) novoID() string { s.proximoID++; return fmt.Sprintf("id%03d", s.proximoID) }

func hashDe(n *noSim) string {
	if n.pasta {
		return ""
	}
	return "h:" + n.conteudo
}

func (s *simulador) incerto(c string) bool {
	return slices.ContainsFunc(s.incertos, func(i string) bool { return modelo.Chave(i) == modelo.Chave(c) || modelo.Dentro(c, i) })
}

func (s *simulador) entrada() ([]modelo.Base, modelo.Varredura, []modelo.Remoto) {
	base := slices.Collect(maps.Values(s.base))
	v := modelo.Varredura{Incertos: slices.Clone(s.incertos)}
	for _, n := range s.local {
		if !s.incerto(n.caminho) {
			v.Itens = append(v.Itens, modelo.Local{Caminho: n.caminho, Pasta: n.pasta, Tamanho: int64(len(n.conteudo)), Hash: hashDe(n)})
		}
	}
	var rs []modelo.Remoto
	for _, n := range s.nuvem {
		rs = append(rs, modelo.Remoto{ID: n.id, Caminho: n.caminho, Pasta: n.pasta, Tamanho: int64(len(n.conteudo)), Etag: hashDe(n)})
	}
	return base, v, rs
}

func (s *simulador) planejar() modelo.Plano {
	b, l, r := s.entrada()
	return Decidir(b, l, r, opTeste)
}

// baseLivre recusa antes de agir o que o banco recusaria depois: um caminho que já é de outro ID.
func (s *simulador) baseLivre(a modelo.Acao) error {
	ocupado := func(id, c string) error {
		for k, o := range s.base {
			if k != id && modelo.Chave(o.Caminho) == modelo.Chave(c) {
				return fmt.Errorf("base: %q já é de %s", c, k)
			}
		}
		return nil
	}
	switch a.Tipo {
	case modelo.CriarPastaLocal, modelo.CriarPastaRemota, modelo.Baixar, modelo.Enviar, modelo.Registrar:
		return ocupado(a.ID, a.Caminho)
	case modelo.MoverLocal, modelo.MoverRemoto:
		b, ok := s.base[a.ID]
		if !ok {
			return nil
		}
		for k, o := range s.base {
			if k == a.ID || modelo.Dentro(o.Caminho, b.Caminho) {
				if err := ocupado(k, a.Destino+o.Caminho[len(b.Caminho):]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *simulador) anotarBase(b modelo.Base) error {
	if !s.semBase {
		s.base[b.ID] = b
	}
	return nil
}

func (s *simulador) moverBase(id, para string) error {
	b, ok := s.base[id]
	if !ok {
		return nil
	}
	de := b.Caminho
	for k, o := range s.base {
		if k == id || modelo.Dentro(o.Caminho, de) {
			o.Caminho = para + o.Caminho[len(de):]
			if err := s.anotarBase(o); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *simulador) lugarNaNuvem(a modelo.Acao) (*noSim, error) {
	n := s.nuvem.porID(a.ID)
	if n == nil {
		return nil, fmt.Errorf("a nuvem não tem %s", a.ID)
	}
	if !s.descuidado && modelo.Chave(n.caminho) != modelo.Chave(a.Caminho) {
		return nil, fmt.Errorf("%s está em %q, e não em %q", a.ID, n.caminho, a.Caminho)
	}
	return n, nil
}

// executar confere as condições e aplica uma ação, como o contrato descreve.
func (s *simulador) executar(a modelo.Acao) error {
	if err := s.baseLivre(a); err != nil {
		return err
	}
	l := s.local.em(a.Caminho)
	// Do lado de cá, o incerto nunca é tocado, nem indiretamente.
	toca := func(c string) bool {
		return s.incerto(c) || slices.ContainsFunc(s.incertos, func(i string) bool { return modelo.Dentro(i, c) })
	}
	switch a.Tipo {
	case modelo.MoverLocal, modelo.SepararConflito, modelo.ExcluirLocal, modelo.Baixar:
		if toca(a.Caminho) || a.Destino != "" && toca(a.Destino) {
			return fmt.Errorf("VIOLAÇÃO: mexe num incerto")
		}
	case modelo.ExcluirRemoto:
		// Se o incerto está abaixo do lugar de um arquivo, é porque lá agora há uma pasta: o arquivo
		// sumiu mesmo.
		if b, ok := s.base[a.ID]; ok && (s.incerto(b.Caminho) || b.Pasta && toca(b.Caminho)) {
			return fmt.Errorf("VIOLAÇÃO: exclui um incerto")
		}
	case modelo.MoverRemoto:
		// Caminho é o da nuvem: o item daqui, que foi visto, está em Destino.
		if s.incerto(a.Destino) {
			return fmt.Errorf("VIOLAÇÃO: age num incerto")
		}
	default:
		if s.incerto(a.Caminho) || a.Destino != "" && s.incerto(a.Destino) {
			return fmt.Errorf("VIOLAÇÃO: age num incerto")
		}
	}
	// Um movimento só de maiúsculas que foi pulado: gravar o nome novo na base o desfaria depois.
	if a.Tipo == modelo.Baixar && a.Hash != "" || a.Tipo == modelo.Enviar && a.Etag != "" {
		for _, n := range []*noSim{l, s.nuvem.porID(a.ID)} {
			if n != nil && modelo.Nome(n.caminho) != modelo.Nome(a.Caminho) {
				return fmt.Errorf("o nome ainda é %q", n.caminho)
			}
		}
	}
	switch a.Tipo {
	case modelo.CriarPastaLocal:
		n, err := s.lugarNaNuvem(a)
		if err != nil {
			return err
		}
		if err := s.local.criar(noSim{caminho: a.Caminho, pasta: true}); err != nil {
			return err
		}
		return s.anotarBase(modelo.Base{ID: n.id, Caminho: a.Caminho, Pasta: true})
	case modelo.CriarPastaRemota:
		if l == nil || !l.pasta {
			return fmt.Errorf("a pasta não existe aqui")
		}
		id := s.novoID()
		if err := s.nuvem.criar(noSim{id: id, caminho: a.Caminho, pasta: true}); err != nil {
			return err
		}
		return s.anotarBase(modelo.Base{ID: id, Caminho: a.Caminho, Pasta: true})
	case modelo.Baixar:
		n, err := s.lugarNaNuvem(a)
		if err != nil {
			return err
		}
		if hashDe(n) != a.Etag {
			return fmt.Errorf("etag é %s", hashDe(n))
		}
		if a.Hash == "" {
			if err := s.local.criar(noSim{caminho: a.Caminho, conteudo: n.conteudo}); err != nil {
				return err
			}
		} else {
			if l == nil || hashDe(l) != a.Hash {
				return fmt.Errorf("o arquivo daqui é outro")
			}
			if !s.naNuvem[l.conteudo] {
				return fmt.Errorf("VIOLAÇÃO: sobrescreve %q, que a nuvem nunca teve", l.conteudo)
			}
			l.conteudo = n.conteudo
		}
		return s.anotarBase(modelo.Base{ID: n.id, Caminho: a.Caminho, Etag: a.Etag, Tamanho: int64(len(n.conteudo))})
	case modelo.Enviar:
		if l == nil || l.pasta || hashDe(l) != a.Hash {
			return fmt.Errorf("o arquivo daqui é outro")
		}
		id := a.ID
		if a.Etag == "" {
			id = s.novoID()
			if a.ID != "" {
				return fmt.Errorf("envio novo com ID")
			}
			if err := s.nuvem.criar(noSim{id: id, caminho: a.Caminho, conteudo: l.conteudo}); err != nil {
				return err
			}
		} else {
			n, err := s.lugarNaNuvem(a)
			if err != nil {
				return err
			}
			if hashDe(n) != a.Etag {
				return fmt.Errorf("etag é %s", hashDe(n))
			}
			if s.semBase {
				s.emVersao[n.conteudo] = true
			}
			n.conteudo = l.conteudo
		}
		s.naNuvem[l.conteudo] = true
		return s.anotarBase(modelo.Base{ID: id, Caminho: a.Caminho, Etag: a.Hash, Tamanho: int64(len(l.conteudo))})
	case modelo.MoverLocal, modelo.SepararConflito:
		if l == nil || hashDe(l) != a.Hash || l.pasta != a.Pasta {
			return fmt.Errorf("o item daqui é outro")
		}
		if err := s.local.mover(l.caminho, a.Destino); err != nil {
			return err
		}
		if a.Tipo == modelo.SepararConflito {
			return nil
		}
		return s.moverBase(a.ID, a.Destino)
	case modelo.MoverRemoto:
		n, err := s.lugarNaNuvem(a)
		if err != nil {
			return err
		}
		if hashDe(n) != a.Etag {
			return fmt.Errorf("etag é %s", hashDe(n))
		}
		if err := s.nuvem.mover(n.caminho, a.Destino); err != nil {
			return err
		}
		return s.moverBase(a.ID, a.Destino)
	case modelo.ExcluirLocal:
		if l == nil || hashDe(l) != a.Hash || l.pasta != a.Pasta {
			return fmt.Errorf("o item daqui é outro")
		}
		if len(s.local.dentro(a.Caminho)) > 0 {
			return fmt.Errorf("a pasta não está vazia")
		}
		delete(s.base, a.ID)
		if s.semBase {
			return nil
		}
		s.lixeiraLocal = append(s.lixeiraLocal, l.conteudo)
		delete(s.local, modelo.Chave(a.Caminho))
		return nil
	case modelo.ExcluirRemoto:
		n, err := s.lugarNaNuvem(a)
		if err != nil {
			return err
		}
		if hashDe(n) != a.Etag {
			return fmt.Errorf("etag é %s", hashDe(n))
		}
		// Vazia do que é sincronizado: um Thumbs.db lá dentro vai para a lixeira com a pasta.
		dentro := s.nuvem.dentro(n.caminho)
		for _, m := range dentro {
			if !modelo.CaminhoIgnorado(m.caminho) {
				return fmt.Errorf("a pasta não está vazia")
			}
		}
		delete(s.base, a.ID)
		if s.semBase {
			return nil
		}
		for _, m := range dentro {
			s.removido[m.conteudo] = true
			delete(s.nuvem, modelo.Chave(m.caminho))
		}
		s.lixeira = append(s.lixeira, n.conteudo)
		delete(s.nuvem, modelo.Chave(n.caminho))
		return nil
	case modelo.Registrar:
		n, err := s.lugarNaNuvem(a)
		if err != nil {
			return err
		}
		if l == nil || l.pasta != n.pasta || hashDe(l) != a.Etag || hashDe(n) != a.Etag {
			return fmt.Errorf("os lados não estão iguais")
		}
		return s.anotarBase(modelo.Base{ID: a.ID, Caminho: a.Caminho, Pasta: a.Pasta, Etag: a.Etag, Tamanho: int64(len(l.conteudo))})
	case modelo.Esquecer:
		if _, ok := s.base[a.ID]; !ok {
			return fmt.Errorf("a base não tem %s", a.ID)
		}
		delete(s.base, a.ID)
		return nil
	}
	return fmt.Errorf("ação desconhecida %q", a.Tipo)
}

// iguais compara os dois lados, inclusive maiúsculas.
func (s *simulador) iguais() error {
	if len(s.local) != len(s.nuvem) || len(s.base) != len(s.nuvem) {
		return fmt.Errorf("%d itens aqui, %d na nuvem, %d na base", len(s.local), len(s.nuvem), len(s.base))
	}
	for k, n := range s.nuvem {
		if l := s.local[k]; l == nil || l.caminho != n.caminho || l.pasta != n.pasta || l.conteudo != n.conteudo {
			return fmt.Errorf("%q difere", n.caminho)
		}
		if b := s.base[n.id]; b.Caminho != n.caminho || b.Etag != hashDe(n) || b.Pasta != n.pasta {
			return fmt.Errorf("a base de %q está errada: %+v", n.caminho, b)
		}
	}
	return nil
}

const repetidos = "xyz"

// conteudoNovo é quase sempre único, para dar para seguir cada conteúdo; às vezes é vazio ou
// repetido, para provocar ambiguidade.
func (s *simulador) conteudoNovo(r *rand.Rand) string {
	switch r.IntN(12) {
	case 0:
		return ""
	case 1, 2:
		return repetidos[:1+r.IntN(3)]
	}
	s.proximoConteudo++
	return fmt.Sprintf("conteúdo %d", s.proximoConteudo)
}

func unico(c string) bool { return len(c) > len(repetidos) }

// mexer faz uma operação da pessoa num dos lados.
func (s *simulador) mexer(r *rand.Rand, a arvoreSim) {
	lado := "local"
	novoID := func() string { return "" }
	if fmt.Sprintf("%p", a) == fmt.Sprintf("%p", s.nuvem) {
		lado, novoID = "nuvem", s.novoID
	}
	nomes := []string{"a.txt", "b.txt", "A.txt", "c", "C", "P", "Q", "p", "R.x"}
	if lado == "nuvem" && s.nomesRuins {
		nomes = append(nomes, "a:b", "con", "desktop.ini", "fim.")
	}
	var itens, pastas []string
	pastas = append(pastas, "Empresa", "Pessoal")
	for _, k := range slices.Sorted(maps.Keys(a)) {
		itens = append(itens, a[k].caminho)
		if a[k].pasta {
			pastas = append(pastas, a[k].caminho)
		}
	}
	sorteado := func(v []string) string { return v[r.IntN(len(v))] }
	livre := func() string { return sorteado(pastas) + "/" + sorteado(nomes) }
	anotar := func(f string, x ...any) { s.anotar(lado+": "+f, x...) }
	sumir := func(n *noSim, excluindo bool) {
		for _, m := range append(a.dentro(n.caminho), n) {
			if !m.pasta {
				s.removido[m.conteudo] = true
				s.excluido[m.conteudo] = excluindo
			}
		}
	}
	guardar := func(c string) {
		if lado == "nuvem" {
			s.naNuvem[c] = true
		}
	}
	marcar := func(n *noSim) {
		for _, m := range append(a.dentro(n.caminho), n) {
			s.mexido[m.conteudo] = true
		}
	}
	excluir := func(n *noSim) {
		sumir(n, true)
		for _, m := range a.dentro(n.caminho) {
			delete(a, modelo.Chave(m.caminho))
		}
		delete(a, modelo.Chave(n.caminho))
		// Excluir uma de duas cópias (um ciclo interrompido pode deixar duas) não é querer que o
		// conteúdo suma.
		for _, m := range a {
			delete(s.excluido, m.conteudo)
		}
	}
	op := r.IntN(22)
	if len(itens) == 0 && op > 6 {
		op = r.IntN(7)
	}
	switch {
	case op < 5:
		c, t := livre(), s.conteudoNovo(r)
		if a.criar(noSim{id: novoID(), caminho: c, conteudo: t}) == nil {
			guardar(t)
			anotar("cria %s = %q", c, t)
		}
	case op < 7:
		c := livre()
		if a.criar(noSim{id: novoID(), caminho: c, pasta: true}) == nil {
			anotar("cria pasta %s", c)
		}
	case op < 10:
		if n := a.em(sorteado(itens)); !n.pasta {
			sumir(n, false)
			n.conteudo = s.conteudoNovo(r)
			guardar(n.conteudo)
			anotar("edita %s = %q", n.caminho, n.conteudo)
		}
	case op < 14:
		de, para := sorteado(itens), livre()
		n := a.em(de)
		if a.mover(de, para) == nil {
			marcar(n)
			anotar("move %s para %s", de, para)
			if !n.pasta && r.IntN(4) == 0 {
				sumir(n, false)
				n.conteudo = s.conteudoNovo(r)
				guardar(n.conteudo)
				anotar("edita %s = %q", n.caminho, n.conteudo)
			}
		}
	case op < 15: // só maiúsculas
		de := sorteado(itens)
		nome := strings.ToUpper(modelo.Nome(de))
		if nome == modelo.Nome(de) {
			nome = strings.ToLower(nome)
		}
		if a.mover(de, modelo.Pai(de)+"/"+nome) == nil {
			anotar("muda maiúsculas de %s", de)
		}
	case op < 17: // troca dois nomes
		x, y := sorteado(itens), sorteado(itens)
		if x != y && !modelo.Dentro(x, y) && !modelo.Dentro(y, x) {
			marcar(a.em(x))
			marcar(a.em(y))
			for _, m := range [][2]string{{x, x + "-t"}, {y, x}, {x + "-t", y}} {
				if err := a.mover(m[0], m[1]); err != nil {
					panic(err)
				}
			}
			anotar("troca %s e %s", x, y)
		}
	case op < 20:
		n := a.em(sorteado(itens))
		excluir(n)
		anotar("exclui %s", n.caminho)
	default: // troca o tipo
		n := a.em(sorteado(itens))
		excluir(n)
		novo := noSim{id: novoID(), caminho: n.caminho, pasta: !n.pasta}
		if n.pasta {
			novo.conteudo = s.conteudoNovo(r)
			guardar(novo.conteudo)
		}
		if err := a.criar(novo); err != nil && !s.nomesRuins {
			panic(err)
		}
		anotar("troca o tipo de %s = %q", n.caminho, novo.conteudo)
	}
}

func (s *simulador) conteudos() map[string]bool {
	r := map[string]bool{}
	for _, a := range []arvoreSim{s.local, s.nuvem} {
		for _, n := range a {
			if !n.pasta {
				r[n.conteudo] = true
			}
		}
	}
	return r
}

func descrever(a modelo.Acao) string {
	s := string(a.Tipo) + " " + a.Caminho
	if a.Destino != "" {
		s += " > " + a.Destino
	}
	return fmt.Sprintf("%s [id=%s etag=%s hash=%s]", s, a.ID, a.Etag, a.Hash)
}

// cenario roda uma história inteira e devolve o que deu errado.
func cenario(sem uint64) (s *simulador, err error) {
	r := rand.New(rand.NewPCG(sem, 1))
	s = novoSimulador()
	s.descuidado = r.IntN(2) == 0
	s.nomesRuins = r.IntN(6) == 0
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("pânico: %v\n%s", p, debug.Stack())
		}
	}()

	rodar := func(ate int, falhas float64) (int, error) {
		p := s.planejar()
		pulou := false
		for k, a := range p.Acoes {
			if k == ate {
				if r.IntN(2) == 0 {
					s.semBase = true
					s.anotar("  (sem gravar na base) %s", descrever(a))
					err := s.executar(a)
					s.semBase = false
					if err != nil {
						return 0, fmt.Errorf("%s: %w", descrever(a), err)
					}
				}
				s.anotar("--- interrompido")
				break
			}
			if r.Float64() < falhas {
				s.anotar("  (pulada) %s", descrever(a))
				pulou = true
				continue
			}
			err := s.executar(a)
			s.anotar("  %s", descrever(a))
			if err != nil {
				s.anotar("    recusada: %v", err)
				// Depois de uma ação pulada, recusar as que dependiam dela é o esperado.
				if !pulou || strings.Contains(err.Error(), "VIOLAÇÃO") {
					return 0, fmt.Errorf("%s: %w", descrever(a), err)
				}
			}
		}
		return len(p.Acoes), nil
	}
	estabilizar := func(limpo bool) error {
		s.incertos = nil
		antes := s.conteudos()
		for ciclo := 1; ; ciclo++ {
			s.anotar("--- ciclo %d", ciclo)
			n, err := rodar(-1, 0)
			if err != nil {
				return err
			}
			if n == 0 {
				break
			}
			if ciclo == 4 {
				return fmt.Errorf("não estabilizou")
			}
		}
		if err := s.iguais(); err != nil && !s.nomesRuins {
			return err
		}
		depois := s.conteudos()
		for c := range antes {
			if !depois[c] && !s.removido[c] && !s.emVersao[c] {
				return fmt.Errorf("sumiu %q, que ninguém excluiu", c)
			}
			if limpo && !s.nomesRuins && depois[c] && s.excluido[c] && !s.mexido[c] && unico(c) {
				return fmt.Errorf("%q foi excluído e voltou", c)
			}
		}
		return nil
	}

	for range 4 + r.IntN(10) {
		s.mexer(r, []arvoreSim{s.local, s.nuvem}[r.IntN(2)])
	}
	if err := estabilizar(true); err != nil {
		return s, err
	}
	for range 1 + r.IntN(3) {
		limpo := true
		clear(s.excluido)
		clear(s.mexido)
		clear(s.emVersao)
		for range 1 + r.IntN(3) {
			for range 1 + r.IntN(6) {
				s.mexer(r, []arvoreSim{s.local, s.nuvem}[r.IntN(2)])
			}
			if r.IntN(2) == 0 {
				continue
			}
			limpo = false
			s.incertos = nil
			if itens := slices.Sorted(maps.Keys(s.local)); len(itens) > 0 && r.IntN(2) == 0 {
				for range 1 + r.IntN(2) {
					s.incertos = append(s.incertos, s.local[itens[r.IntN(len(itens))]].caminho)
				}
			}
			s.anotar("--- ciclo com incertos %q", s.incertos)
			ate, falhas := -1, 0.0
			switch r.IntN(3) {
			case 0:
				ate = r.IntN(12)
			case 1:
				falhas = 0.3
			}
			antes := s.conteudos()
			if _, err := rodar(ate, falhas); err != nil {
				return s, err
			}
			depois := s.conteudos()
			for c := range antes {
				if !depois[c] && !s.removido[c] && !s.emVersao[c] {
					return s, fmt.Errorf("sumiu %q, que ninguém excluiu", c)
				}
			}
		}
		if err := estabilizar(limpo); err != nil {
			return s, err
		}
	}

	// A mesma entrada em outra ordem dá o mesmo plano.
	for range 5 {
		s.mexer(r, []arvoreSim{s.local, s.nuvem}[r.IntN(2)])
	}
	b, l, n := s.entrada()
	p := Decidir(b, l, n, opTeste)
	r.Shuffle(len(b), func(i, j int) { b[i], b[j] = b[j], b[i] })
	r.Shuffle(len(l.Itens), func(i, j int) { l.Itens[i], l.Itens[j] = l.Itens[j], l.Itens[i] })
	r.Shuffle(len(n), func(i, j int) { n[i], n[j] = n[j], n[i] })
	if q := Decidir(b, l, n, opTeste); !slices.Equal(p.Acoes, q.Acoes) || !slices.Equal(p.Avisos, q.Avisos) {
		return s, fmt.Errorf("a ordem da entrada mudou o plano")
	}

	for _, a := range p.Acoes {
		s.anotar("  (só planejado) %s", descrever(a))
	}

	// Trazer de volta: nenhum arquivo é excluído, e o resto segue.
	s.anotar("--- trazer de volta")
	var pedidos []string
	for _, a := range p.Acoes {
		if exclui(a) && !a.Pasta {
			pedidos = append(pedidos, strings.TrimPrefix(a.Hash+a.Etag, "h:"))
		}
	}
	for _, id := range TrazerDeVolta(b, l, n, opTeste) {
		delete(s.base, id)
	}
	if q := s.planejar(); slices.ContainsFunc(q.Acoes, exclui) {
		for _, a := range q.Acoes {
			s.anotar("  (só planejado) %s", descrever(a))
		}
		n, _ := Exclusoes(q, 0)
		return s, fmt.Errorf("ainda excluiria %d arquivos", n)
	}
	clear(s.excluido)
	if err := estabilizar(false); err != nil {
		return s, err
	}
	depois := s.conteudos()
	for _, c := range pedidos {
		if !depois[c] {
			return s, fmt.Errorf("%q seria excluído, e não voltou", c)
		}
	}
	return s, nil
}

// umLadoSo: se só um dos lados mexe, é a árvore dele que vale no fim, até nas maiúsculas, ainda que
// ações sejam puladas ou o plano pare no meio.
func umLadoSo(sem uint64) (s *simulador, err error) {
	r := rand.New(rand.NewPCG(sem, 2))
	s = novoSimulador()
	lado := []arvoreSim{s.local, s.nuvem}[r.IntN(2)]
	esqueceu := false
	for range 4 + r.IntN(20) {
		s.mexer(r, lado)
		if r.IntN(3) > 0 {
			continue
		}
		s.anotar("--- ciclo com falhas")
		ate := r.IntN(20)
		for k, a := range s.planejar().Acoes {
			if k == ate {
				break
			}
			if r.IntN(3) == 0 {
				s.anotar("  (pulada) %s", descrever(a))
			} else if err := s.executar(a); err != nil {
				s.anotar("  %s: recusada: %v", descrever(a), err)
			} else {
				s.anotar("  %s", descrever(a))
				esqueceu = esqueceu || a.Tipo == modelo.Esquecer
			}
		}
	}
	conteudos := func() map[string]string {
		r := map[string]string{}
		for _, n := range lado {
			r[n.caminho] = hashDe(n)
		}
		return r
	}
	quer := conteudos()
	s.anotar("--- fim")
	if err := s.terminar(nil); err != nil {
		return s, err
	}
	tem := conteudos()
	if esqueceu {
		// Parar logo depois de um Esquecer pode trazer um item de volta, ou deixar uma cópia a mais.
		// Nunca a menos.
		maps.DeleteFunc(tem, func(c, _ string) bool { _, ok := quer[c]; return !ok })
	}
	if !maps.Equal(quer, tem) {
		return s, fmt.Errorf("uma mudança foi desfeita:\nera   %q\nficou %q", quer, tem)
	}
	return s, nil
}

func TestAleatorio(t *testing.T) { aleatorio(t, cenario) }

func TestAleatorioUmLadoSo(t *testing.T) { aleatorio(t, umLadoSo) }

func aleatorio(t *testing.T, cenario func(uint64) (*simulador, error)) {
	const blocos = 8
	for b := range uint64(blocos) {
		t.Run(fmt.Sprint(b), func(t *testing.T) {
			t.Parallel()
			for k := b; k < uint64(*cenarios); k += blocos {
				if s, err := cenario(*semente + k); err != nil {
					t.Fatalf("semente %d: %v\n%s\naqui:\n%v\nnuvem:\n%v", *semente+k, err, strings.Join(s.diario, "\n"), s.local, s.nuvem)
				}
			}
		})
	}
}
