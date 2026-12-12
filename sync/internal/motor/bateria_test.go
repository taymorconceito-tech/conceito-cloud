package motor

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/servidorteste"
)

// Bateria do ADR 0006: dois computadores com o programa inteiro, contra a api de verdade.
// Para rodar mais: go test ./internal/motor -run Bateria -rodadas 50 -semente 7
var (
	rodadas = flag.Int("rodadas", 8, "quantas rodadas da bateria aleatória")
	semente = flag.Uint64("semente", 20261212, "semente da bateria")
)

// conteudos junta tudo o que existe em algum lugar recuperável: pastas, excluídos guardados aqui e,
// na nuvem, arquivos, versões e lixeira.
func conteudos(t testing.TB, s servidorteste.Servidor, pcs ...*pc) map[string]bool {
	t.Helper()
	r := map[string]bool{}
	raizes := []string{s.Dados}
	for _, p := range pcs {
		raizes = append(raizes, p.raiz)
	}
	for _, raiz := range raizes {
		_ = filepath.WalkDir(raiz, func(abs string, d os.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if b, err := os.ReadFile(abs); err == nil {
					r[string(b)] = true
				}
			}
			return nil
		})
	}
	return r
}

// convergir espera os dois ficarem iguais e quietos, aceitando as exclusões que pedirem resposta.
func convergir(t testing.TB, a, b *pc) {
	t.Helper()
	iguais := 0
	for fim := time.Now().Add(60 * time.Second); time.Now().Before(fim); time.Sleep(100 * time.Millisecond) {
		a.ResolverExclusoes(true)
		b.ResolverExclusoes(true)
		a.SincronizarAgora()
		b.SincronizarAgora()
		time.Sleep(100 * time.Millisecond)
		sa, sb := a.Status(), b.Status()
		if sa.Estado == modelo.Sincronizado && sb.Estado == modelo.Sincronizado && slices.Equal(a.comPastas(), b.comPastas()) {
			if iguais++; iguais >= 4 {
				return
			}
			continue
		}
		iguais = 0
	}
	t.Fatalf("não ficaram iguais\nA %+v\n  %s\nB %+v\n  %s", a.Status(), strings.Join(a.comPastas(), "\n  "), b.Status(), strings.Join(b.comPastas(), "\n  "))
}

func (p *pc) comPastas() []string {
	r := p.arvore()
	_ = filepath.WalkDir(p.raiz, func(abs string, d os.DirEntry, err error) error {
		if c, _ := filepath.Rel(p.raiz, abs); err == nil && d.IsDir() && !strings.HasPrefix(c, modelo.PrefixoInterno) {
			r = append(r, c+"/")
		}
		return nil
	})
	slices.Sort(r)
	return r
}

// mexer faz uma operação qualquer na pasta, como uma pessoa faria. Devolve o conteúdo que criou.
func (p *pc) mexer(r *rand.Rand, n int) string {
	var arquivos, pastas []string
	_ = filepath.WalkDir(p.abs("Empresa"), func(abs string, d os.DirEntry, err error) error {
		if err != nil || strings.HasPrefix(d.Name(), modelo.PrefixoInterno) {
			return nil
		}
		if d.IsDir() {
			pastas = append(pastas, abs)
		} else {
			arquivos = append(arquivos, abs)
		}
		return nil
	})
	if len(pastas) == 0 {
		return ""
	}
	pasta := pastas[r.IntN(len(pastas))]
	nome := []string{"a", "b", "c", "A", "relatório.docx"}[r.IntN(5)]
	destino := filepath.Join(pasta, nome)
	salvar := func(onde string) string {
		texto := fmt.Sprintf("conteúdo %d de %s", n, p.s.Contas[p.conta].Usuario)
		// Como o Office: grava ao lado e troca.
		if os.WriteFile(onde+".tmp", []byte(texto), 0o644) != nil {
			return ""
		}
		relogio.Add(int64(time.Second))
		data := time.Unix(0, relogio.Load())
		_ = os.Chtimes(onde+".tmp", data, data)
		if os.Rename(onde+".tmp", onde) != nil {
			os.Remove(onde + ".tmp")
			return ""
		}
		return texto
	}
	// Como no Windows: não cria um nome que só difira em maiúsculas de outro, nem sobrescreve movendo.
	livre := func(onde string) bool {
		entradas, _ := os.ReadDir(filepath.Dir(onde))
		return !slices.ContainsFunc(entradas, func(e os.DirEntry) bool { return modelo.Chave(e.Name()) == modelo.Chave(filepath.Base(onde)) })
	}
	switch k := r.IntN(10); {
	case k < 3 && livre(destino):
		return salvar(destino)
	case k < 6 && len(arquivos) > 0:
		return salvar(arquivos[r.IntN(len(arquivos))])
	case k == 6 && livre(destino+" pasta"):
		_ = os.Mkdir(destino+" pasta", 0o755)
	case k == 7 && len(arquivos) > 0 && livre(destino):
		_ = os.Rename(arquivos[r.IntN(len(arquivos))], destino)
	case k == 8 && len(pastas) > 1 && livre(destino+" pasta"):
		_ = os.Rename(pastas[1+r.IntN(len(pastas)-1)], destino+" pasta")
	case k == 9 && len(arquivos) > 3:
		_ = os.Remove(arquivos[r.IntN(len(arquivos))])
	}
	return ""
}

func TestBateriaAleatoria(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	a.ateEstar(modelo.Sincronizado)
	b.ateEstar(modelo.Sincronizado)
	r := rand.New(rand.NewPCG(*semente, 0))
	n := 0
	for rodada := range *rodadas {
		// Só o que a pessoa deixou de lado por conta própria pode sumir: o texto que ela mesma
		// sobrescreveu ou apagou antes de o programa ver. Os últimos de cada arquivo ficam.
		for range 25 {
			p := []*pc{a, b}[r.IntN(2)]
			n++
			p.mexer(r, n)
			switch r.IntN(12) {
			case 0:
				p.caida.Store(true)
			case 1:
				p.caida.Store(false)
			case 2:
				p.parar()
				p.ligar(s.Contas[p.conta].Senha)
			case 3:
				p.Pausar()
			case 4:
				p.Retomar()
			case 5:
				p.ResolverExclusoes(r.IntN(2) == 0)
			}
			time.Sleep(time.Duration(r.IntN(120)) * time.Millisecond)
		}
		// Daqui em diante ninguém mexe: tudo o que está nas pastas agora tem de continuar existindo.
		antes := append(a.arvore(), b.arvore()...)
		for _, p := range []*pc{a, b} {
			p.caida.Store(false)
			p.Retomar()
		}
		convergir(t, a, b)
		depois := conteudos(t, s, a, b)
		for _, l := range antes {
			if _, texto, _ := strings.Cut(l, "="); !depois[texto] {
				t.Fatalf("rodada %d: sumiu %q", rodada, l)
			}
		}
		if t.Failed() {
			return
		}
	}
}

// A conexão cai a cada poucos pedidos, no meio de envios e downloads.
func TestBateriaRedeRuim(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	r := rand.New(rand.NewPCG(*semente, 1))
	var quer []string
	for i := range 40 {
		c, texto := fmt.Sprintf("Empresa/p%d/%d.bin", i%5, i), strings.Repeat(fmt.Sprintf("%08d", i), 1+r.IntN(40000))
		a.escrever(c, texto)
		quer = append(quer, c+"="+texto)
	}
	fim := make(chan struct{})
	parou := make(chan struct{})
	go func() {
		defer close(parou)
		for k := 0; ; k++ {
			select {
			case <-fim:
				return
			case <-time.After(time.Duration(20+k%7*30) * time.Millisecond):
				a.caida.Store(k%3 == 0)
				b.caida.Store(k%4 == 0)
			}
		}
	}()
	slices.Sort(quer)
	for fim := time.Now().Add(90 * time.Second); !slices.Equal(b.arvore(), quer); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(fim) {
			t.Fatalf("chegaram %d de %d; A %+v, B %+v", len(b.arvore()), len(quer), a.Status(), b.Status())
		}
	}
	close(fim)
	<-parou
	a.caida.Store(false)
	b.caida.Store(false)
	convergir(t, a, b)
	if !slices.Equal(a.arvore(), quer) {
		t.Error("a origem mudou")
	}
}

func TestBateria5000Arquivos(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	a.ateEstar(modelo.Sincronizado)
	a.Pausar()
	for i := range 5000 {
		a.escrever(fmt.Sprintf("Empresa/p%d/q%d/%d.txt", i%10, i%70, i), fmt.Sprint("arquivo ", i))
	}
	comeco := time.Now()
	a.Retomar()
	esperar := func(oque string, f func() bool) {
		t.Helper()
		for fim := time.Now().Add(8 * time.Minute); !f(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(fim) {
				t.Fatalf("%s: A %+v, B %+v", oque, a.Status(), b.Status())
			}
		}
		t.Logf("%s: %s", oque, time.Since(comeco).Round(100*time.Millisecond))
		comeco = time.Now()
	}
	quieto := func(p *pc) bool { st := p.Status(); return st.Estado == modelo.Sincronizado && st.Pendentes == 0 }
	esperar("enviar e baixar 5 mil", func() bool { return len(b.arvore()) == 5000 && quieto(a) && quieto(b) })
	certo(t, os.Rename(a.abs("Empresa/p1"), a.abs("Empresa/renomeada")))
	esperar("renomear uma pasta", func() bool {
		_, err := os.Stat(b.abs("Empresa/p1"))
		return os.IsNotExist(err) && len(b.arvore()) == 5000
	})
	a.escrever("Empresa/renomeada/um.txt", "mais um")
	esperar("mais um arquivo", func() bool { return len(b.arvore()) == 5001 })
	if !slices.Equal(a.arvore(), b.arvore()) {
		t.Error("ficaram diferentes")
	}
}
