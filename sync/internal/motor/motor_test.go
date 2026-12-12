package motor

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"conceito-cloud/sync/internal/decisao"
	"conceito-cloud/sync/internal/estado"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/nuvem"
	"conceito-cloud/sync/internal/servidorteste"
)

func certo(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// pc é um computador com o motor rodando, atrás de uma rede que pode cair.
type pc struct {
	*Motor
	t     testing.TB
	raiz  string
	caida atomic.Bool
	// parar encerra o motor e espera. ligar começa outro com o mesmo estado, como num reinício.
	parar func()
	dir   string
	url   string
	s     servidorteste.Servidor
	conta int
}

func novoPC(t testing.TB, s servidorteste.Servidor, conta int) *pc {
	t.Helper()
	p := &pc{t: t, raiz: filepath.Join(t.TempDir(), "Nuvem"), dir: t.TempDir(), s: s, conta: conta}
	destino, _ := url.Parse(s.URL)
	meio := httputil.NewSingleHostReverseProxy(destino)
	rede := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if p.caida.Load() {
			w.WriteHeader(502)
			return
		}
		meio.ServeHTTP(w, q)
	}))
	t.Cleanup(rede.Close)
	p.url = rede.URL
	certo(t, os.Mkdir(p.raiz, 0o755))
	p.ligar(s.Contas[conta].Senha)
	return p
}

func (p *pc) ligar(senha string) {
	p.t.Helper()
	e, err := estado.Abrir(filepath.Join(p.dir, "estado.db"))
	certo(p.t, err)
	c := p.s.Contas[p.conta]
	p.Motor, err = Novo(Opcoes{Raiz: p.raiz, Servidor: p.url, Usuario: c.Usuario, Nuvem: nuvem.Novo(p.url, c.Usuario, senha), Estado: e,
		Anotar: func(l string) { p.t.Log(c.Usuario, l) }})
	certo(p.t, err)
	p.Motor.t = tempos{300 * time.Millisecond, time.Hour, time.Hour, 50 * time.Millisecond, time.Second, 50 * time.Millisecond, time.Hour}
	ctx, cancelar := context.WithCancel(context.Background())
	fim := make(chan struct{})
	go func() { defer close(fim); _ = p.Rodar(ctx) }()
	feito := false
	p.parar = func() {
		if !feito {
			feito = true
			cancelar()
			<-fim
			certo(p.t, e.Fechar())
		}
	}
	p.t.Cleanup(p.parar)
}

func (p *pc) abs(c string) string { return filepath.Join(p.raiz, filepath.FromSlash(c)) }

func (p *pc) escrever(c, texto string) {
	p.t.Helper()
	certo(p.t, os.MkdirAll(filepath.Dir(p.abs(c)), 0o755))
	certo(p.t, os.WriteFile(p.abs(c), []byte(texto), 0o644))
	relogio.Add(int64(time.Second)) // no passado, para a varredura não esperar o arquivo sossegar
	data := time.Unix(0, relogio.Load())
	certo(p.t, os.Chtimes(p.abs(c), data, data))
}

var relogio atomic.Int64

func init() { relogio.Store(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano()) }

func (p *pc) arvore() []string {
	var r []string
	_ = filepath.WalkDir(p.raiz, func(abs string, d fs.DirEntry, err error) error {
		if err != nil || abs == p.raiz {
			return err
		}
		c, _ := filepath.Rel(p.raiz, abs)
		if strings.HasPrefix(c, modelo.PrefixoInterno) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			b, _ := os.ReadFile(abs)
			r = append(r, c+"="+string(b))
		}
		return nil
	})
	slices.Sort(r)
	return r
}

func ate(t testing.TB, oque string, f func() bool) {
	t.Helper()
	for fim := time.Now().Add(20 * time.Second); time.Now().Before(fim); time.Sleep(20 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatal("não aconteceu:", oque)
}

func (p *pc) ateTer(quer ...string) {
	p.t.Helper()
	slices.Sort(quer)
	defer func() {
		if p.t.Failed() {
			p.t.Logf("tem %q e %+v", p.arvore(), p.Status())
		}
	}()
	ate(p.t, fmt.Sprintf("ter %q", quer), func() bool { return slices.Equal(p.arvore(), quer) })
}

func (p *pc) ateEstar(e modelo.Estado) modelo.Status {
	p.t.Helper()
	var s modelo.Status
	defer func() {
		if p.t.Failed() {
			p.t.Logf("%+v", s)
		}
	}()
	ate(p.t, string(e), func() bool { s = p.Status(); return s.Estado == e })
	return s
}

func TestAndaSozinho(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	a.ateEstar(modelo.Sincronizado)
	b.ateEstar(modelo.Sincronizado)

	a.escrever("Empresa/nova/mais/fundo.txt", "1")
	b.ateTer("Empresa/nova/mais/fundo.txt=1")
	b.escrever("Empresa/nova/mais/fundo.txt", "2") // numa pasta que só passou a existir depois
	a.ateTer("Empresa/nova/mais/fundo.txt=2")
	certo(t, os.Rename(a.abs("Empresa/nova"), a.abs("Empresa/outra")))
	b.ateTer("Empresa/outra/mais/fundo.txt=2")
	b.escrever("Empresa/outra/mais/fundo.txt", "3")
	a.ateTer("Empresa/outra/mais/fundo.txt=3")
	certo(t, os.RemoveAll(a.abs("Empresa/outra")))
	b.ateTer()
	if st := a.ateEstar(modelo.Sincronizado); st.Ultima.IsZero() || len(st.Avisos) > 0 {
		t.Errorf("%+v", st)
	}

	// Mudanças com o programa fechado.
	a.parar()
	a.escrever("Empresa/fechado.txt", "4")
	b.escrever("Empresa/enquanto.txt", "5")
	b.ateEstar(modelo.Sincronizado)
	a.ligar(s.Contas[0].Senha)
	a.ateTer("Empresa/fechado.txt=4", "Empresa/enquanto.txt=5")
	b.ateTer("Empresa/fechado.txt=4", "Empresa/enquanto.txt=5")
}

func TestSemConexao(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	a.escrever("Empresa/fica.txt", "1")
	a.escrever("Empresa/sai.txt", "1")
	b.ateTer("Empresa/fica.txt=1", "Empresa/sai.txt=1")
	a.caida.Store(true)
	a.ateEstar(modelo.SemConexao)
	a.escrever("Empresa/fica.txt", "2")
	a.escrever("Empresa/novo.txt", "3")
	certo(t, os.Remove(a.abs("Empresa/sai.txt")))
	time.Sleep(700 * time.Millisecond)
	a.ateTer("Empresa/fica.txt=2", "Empresa/novo.txt=3")
	b.ateTer("Empresa/fica.txt=1", "Empresa/sai.txt=1")
	a.caida.Store(false)
	b.ateTer("Empresa/fica.txt=2", "Empresa/novo.txt=3")
	a.ateEstar(modelo.Sincronizado)
}

func TestExclusaoEmMassa(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	var todos []string
	for i := range 30 {
		c := fmt.Sprintf("Empresa/p%d/%02d", i%3, i)
		a.escrever(c, fmt.Sprint(i))
		todos = append(todos, fmt.Sprintf("%s=%d", c, i))
	}
	b.ateTer(todos...)
	b.ateEstar(modelo.Sincronizado)
	a.ateEstar(modelo.Sincronizado)
	apagar := func() {
		certo(t, os.RemoveAll(a.abs("Empresa/p0")))
		certo(t, os.RemoveAll(a.abs("Empresa/p1")))
		if st := a.ateEstar(modelo.AguardandoConfirmacao); st.Exclusoes != 20 {
			// A varredura pode ter visto a exclusão pela metade; a conta certa vem em seguida.
			ate(t, "20 exclusões", func() bool { return a.Status().Exclusoes == 20 })
		}
	}
	apagar()
	time.Sleep(time.Second)
	b.ateTer(todos...) // nada anda sem a pessoa decidir
	a.ResolverExclusoes(false)
	a.ateTer(todos...)
	a.ateEstar(modelo.Sincronizado)

	apagar()
	a.ResolverExclusoes(true)
	a.ResolverExclusoes(false) // só vale a primeira resposta
	// Do outro lado também são muitas de uma vez, e lá quem decide é a outra pessoa.
	if st := b.ateEstar(modelo.AguardandoConfirmacao); st.Exclusoes == 0 {
		t.Errorf("%+v", st)
	}
	ate(t, "aceitar tudo", func() bool { // podem chegar em levas, cada uma com a sua pergunta
		b.ResolverExclusoes(true)
		return slices.Equal(b.arvore(), soP2(todos))
	})
	b.ateTer(soP2(todos)...)
	a.ateTer(soP2(todos)...)

	// Desfazer a exclusão à mão também resolve a pergunta.
	a.ateEstar(modelo.Sincronizado)
	certo(t, os.Rename(a.abs("Empresa/p2"), filepath.Join(a.dir, "p2")))
	a.ateEstar(modelo.AguardandoConfirmacao)
	certo(t, os.Rename(filepath.Join(a.dir, "p2"), a.abs("Empresa/p2")))
	a.ateEstar(modelo.Sincronizado)
	b.ateTer(soP2(todos)...)
}

func soP2(v []string) []string {
	return slices.DeleteFunc(slices.Clone(v), func(c string) bool { return !strings.HasPrefix(c, "Empresa/p2/") })
}

func TestPastaQueSome(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	a.escrever("Empresa/x", "1")
	b.ateTer("Empresa/x=1")
	a.ateEstar(modelo.Sincronizado)
	longe := a.raiz + "-fora"
	certo(t, os.Rename(a.raiz, longe))
	if st := a.ateEstar(modelo.ComErro); !strings.Contains(st.Detalhe, "não está no lugar") {
		t.Error(st.Detalhe)
	}
	certo(t, os.Mkdir(a.raiz, 0o755)) // outra pasta, vazia, com o mesmo nome
	time.Sleep(time.Second)
	a.ateEstar(modelo.ComErro)
	b.ateTer("Empresa/x=1")
	certo(t, os.Remove(a.raiz))
	certo(t, os.Rename(longe, a.raiz))
	a.ateEstar(modelo.Sincronizado)
	a.escrever("Empresa/x", "2") // a observação voltou junto
	b.ateTer("Empresa/x=2")

	// Só a pasta do espaço.
	a.ateEstar(modelo.Sincronizado)
	certo(t, os.RemoveAll(a.abs("Empresa")))
	a.ateEstar(modelo.ComErro)
	time.Sleep(700 * time.Millisecond)
	b.ateTer("Empresa/x=2")
	certo(t, os.Mkdir(a.abs("Empresa"), 0o755)) // vazia: pergunta mesmo sendo um arquivo só
	if st := a.ateEstar(modelo.AguardandoConfirmacao); st.Exclusoes != 1 {
		t.Errorf("%+v", st)
	}
	a.ResolverExclusoes(false)
	a.ateTer("Empresa/x=2")
	a.ateEstar(modelo.Sincronizado)
	certo(t, os.Remove(a.abs("Empresa/x"))) // e depois volta ao normal
	b.ateTer()
}

func TestPausar(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	a.ateEstar(modelo.Sincronizado)
	status, cancelar := a.Observar()
	a.Pausar()
	ate(t, "avisar a pausa", func() bool { return (<-status).Estado == modelo.Pausado })
	cancelar()
	cancelar() // repetir não faz mal
	a.escrever("Empresa/x", "1")
	time.Sleep(700 * time.Millisecond)
	if st := a.Status(); st.Estado != modelo.Pausado {
		t.Errorf("%+v", st)
	}
	b.ateTer()
	a.Retomar()
	b.ateTer("Empresa/x=1")
}

func TestSenhaRecusada(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a := novoPC(t, s, 0)
	a.escrever("Empresa/x", "1")
	a.ateEstar(modelo.Sincronizado)
	a.parar()
	a.ligar("errada")
	if st := a.ateEstar(modelo.ComErro); !strings.Contains(st.Detalhe, "senha de app") {
		t.Error(st.Detalhe)
	}
	a.ateTer("Empresa/x=1")
}

// O que não pode ser sincronizado vira aviso, e o resto anda.
func TestAvisos(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, 0), novoPC(t, s, 1)
	a.ateEstar(modelo.Sincronizado)
	a.escrever("Empresa/con.txt", "1")
	a.escrever("Empresa/bom.txt", "2")
	a.escrever("Empresa/~$bom.docx", "3")
	agitado := make(chan struct{})
	go func() { // um programa que não para de gravar
		for {
			select {
			case <-agitado:
				return
			case <-time.After(100 * time.Millisecond):
				_ = os.WriteFile(a.abs("Empresa/agitado.log"), []byte(time.Now().String()), 0o644)
			}
		}
	}()
	b.ateTer("Empresa/bom.txt=2")
	ate(t, "os dois avisos", func() bool { return len(a.Status().Avisos) == 2 })
	a.ateEstar(modelo.Sincronizado)
	if v := a.Status().Avisos; v[0].Caminho != "Empresa/con.txt" || v[1].Caminho != "Empresa/agitado.log" {
		t.Errorf("%+v", v)
	}
	close(agitado)
	certo(t, os.Remove(a.abs("Empresa/con.txt")))
	ate(t, "os avisos saírem", func() bool { st := a.Status(); return len(st.Avisos) == 0 && st.Estado == modelo.Sincronizado })
	ate(t, "o log chegar", func() bool { return len(b.arvore()) == 2 })
}

// Depois de a pessoa aceitar, as pastas vazias que sobram não geram outra pergunta.
func TestAceitarValeParaAsPastas(t *testing.T) {
	m := &Motor{aprovadas: map[string]bool{}, status: modelo.Status{Estado: modelo.AguardandoConfirmacao}, acordar: make(chan struct{}, 1)}
	var base []modelo.Base
	var plano modelo.Plano
	for i := range 10 {
		id := fmt.Sprint(i)
		base = append(base, modelo.Base{ID: id, Caminho: "Empresa/p/" + id})
		plano.Acoes = append(plano.Acoes, modelo.Acao{Tipo: modelo.ExcluirLocal, ID: id})
	}
	conferir := func() bool {
		pare, err := m.conferirExclusoes(&plano, base, modelo.Varredura{}, nil, decisao.Opcoes{})
		certo(t, err)
		return pare
	}
	if !conferir() {
		t.Fatal("devia perguntar")
	}
	m.ResolverExclusoes(true)
	plano.Acoes = append(plano.Acoes, modelo.Acao{Tipo: modelo.ExcluirLocal, ID: "p", Pasta: true})
	if conferir() {
		t.Error("perguntou de novo por causa da pasta")
	}
	plano.Acoes = append(plano.Acoes, modelo.Acao{Tipo: modelo.ExcluirLocal, ID: "outro"})
	if !conferir() {
		t.Error("excluiu o que a pessoa não viu")
	}
}

// A nuvem volta de um backup com os computadores desligados, e mudanças novas alcançam a posição que
// eles conheciam. O que só existe neles tem de continuar existindo.
func TestNuvemRestaurada(t *testing.T) {
	for _, alcancou := range []bool{false, true} {
		t.Run(fmt.Sprint("alcançou=", alcancou), func(t *testing.T) {
			s := servidorteste.Iniciar(t)
			sh := func(c string) {
				t.Helper()
				if o, err := exec.Command("bash", "-c", "set -eo pipefail; "+c).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, o)
				}
			}
			a, b := novoPC(t, s, 0), novoPC(t, s, 1)
			for i := range 30 {
				a.escrever(fmt.Sprintf("Empresa/f%02d", i), fmt.Sprint("x", i))
			}
			a.escrever("Empresa/contrato.txt", "versão 1")
			ate(t, "b tem tudo", func() bool { return len(b.arvore()) == 31 })
			banco, copia := "docker exec -i conceito-teste-db-1 ", t.TempDir()
			sh(fmt.Sprintf("%s pg_dump -U teste -Fc %s > %s/b; cp -a %s %s/dados", banco, s.Banco, copia, s.Dados, copia))

			a.escrever("Empresa/contrato.txt", "versão 2, depois do backup")
			a.escrever("Empresa/novo.txt", "criado depois do backup")
			ate(t, "b tem as novidades", func() bool {
				v := b.arvore()
				return len(v) == 32 && slices.Contains(v, "Empresa/contrato.txt=versão 2, depois do backup")
			})
			a.ateEstar(modelo.Sincronizado)
			b.ateEstar(modelo.Sincronizado)
			a.parar()
			b.parar()

			mais := ""
			if alcancou {
				mais = "INSERT INTO changes (space_id, node_id, tipo, caminho, etag) SELECT space_id, node_id, tipo, caminho, etag FROM changes"
			}
			sh(fmt.Sprintf(`%s pg_restore -U teste --clean --if-exists --single-transaction -d %s < %s/b
				rm -rf %s/{arquivos,.versoes,.lixeira}; cp -a %s/dados/. %s/
				%s psql -q -U teste -d %s -c 'UPDATE nuvem SET geracao = gen_random_uuid()' -c '%s'`,
				banco, s.Banco, copia, s.Dados, copia, s.Dados, banco, s.Banco, mais))

			a.ligar(s.Contas[0].Senha)
			b.ligar(s.Contas[1].Senha)
			convergir(t, a, b)
			for _, p := range []*pc{a, b} {
				j := strings.Join(p.arvore(), "\n")
				for _, quer := range []string{"=versão 1", "=versão 2, depois do backup", "Empresa/novo.txt=criado depois do backup", "Empresa/f29=x29"} {
					if !strings.Contains(j, quer) {
						t.Errorf("falta %q em\n%s", quer, j)
					}
				}
			}
		})
	}
}
