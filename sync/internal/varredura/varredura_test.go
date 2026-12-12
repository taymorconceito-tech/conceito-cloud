package varredura

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

const eu = "https://n.ts.net ana@x.com"

var ontem = time.Now().Add(-24 * time.Hour)

type pasta struct {
	*testing.T
	raiz string
}

func nova(t *testing.T) pasta {
	t.Helper()
	raiz := filepath.Join(t.TempDir(), "Minha Nuvem")
	if err := PrepararRaiz(raiz, eu, []string{"Empresa"}); err != nil {
		t.Fatal(err)
	}
	return pasta{t, raiz}
}

func (p pasta) em(c string) string { return filepath.Join(p.raiz, filepath.FromSlash(c)) }

func (p pasta) certo(err error) {
	p.Helper()
	if err != nil {
		p.Fatal(err)
	}
}

// gravar cria o arquivo já em repouso.
func (p pasta) gravar(c, conteudo string) {
	p.Helper()
	p.certo(os.MkdirAll(filepath.Dir(p.em(c)), 0o755))
	p.certo(os.WriteFile(p.em(c), []byte(conteudo), 0o644))
	p.certo(os.Chtimes(p.em(c), ontem, ontem))
}

func (p pasta) varrer(base ...modelo.Base) modelo.Varredura {
	p.Helper()
	v, err := Varrer(context.Background(), p.raiz, eu, []string{"Empresa"}, base)
	p.certo(err)
	return v
}

// conferir compara os caminhos; pastas terminam com "/".
func (p pasta) conferir(v modelo.Varredura, itens, incertos []string, avisos int) {
	p.Helper()
	var veio []string
	for _, i := range v.Itens {
		c := i.Caminho
		if i.Pasta {
			c += "/"
		}
		veio = append(veio, c)
	}
	if !reflect.DeepEqual(veio, itens) {
		p.Errorf("itens\nveio  %q\nqueria %q", veio, itens)
	}
	if !reflect.DeepEqual(v.Incertos, incertos) {
		p.Errorf("incertos\nveio  %q\nqueria %q", v.Incertos, incertos)
	}
	if len(v.Avisos) != avisos {
		p.Errorf("avisos: %+v", v.Avisos)
	}
}

func somar(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (p pasta) base(c, etag string) modelo.Base {
	p.Helper()
	i, err := os.Lstat(p.em(c))
	p.certo(err)
	return modelo.Base{ID: c, Caminho: c, Pasta: i.IsDir(), Etag: etag, Tamanho: i.Size(), Mtime: i.ModTime()}
}

func TestArvoreEIgnorados(t *testing.T) {
	p := nova(t)
	for _, c := range []string{"Empresa/b.txt", "Empresa/Docs/ação.pdf", "Empresa/a.txt",
		"Empresa/~$a.docx", "Empresa/x.TMP", "Empresa/lixo.tmp/dentro.txt", "Empresa/.conceito-sync-baixa-1", "fora.txt", "Outra/x"} {
		p.gravar(c, c)
	}
	p.gravar("Empresa/vazio", "")
	v := p.varrer()
	p.conferir(v, []string{"Empresa/Docs/", "Empresa/Docs/ação.pdf", "Empresa/a.txt", "Empresa/b.txt", "Empresa/vazio"}, nil, 0)
	a := v.Itens[2]
	if a.Hash != somar("Empresa/a.txt") || a.Tamanho != 13 || !a.Mtime.Equal(p.base("Empresa/a.txt", "").Mtime) || v.Itens[4].Hash != somar("") || v.Itens[0].Hash != "" {
		t.Errorf("veio %+v", v.Itens)
	}
	if !reflect.DeepEqual(v, p.varrer()) {
		t.Error("duas varreduras deram resultados diferentes")
	}
}

func TestReaproveitaHash(t *testing.T) {
	p := nova(t)
	p.gravar("Empresa/A.txt", "um")
	b := p.base("Empresa/A.txt", "da-base")
	b.Caminho = "empresa/a.TXT"
	hash := func(b modelo.Base) string { p.Helper(); return p.varrer(b).Itens[0].Hash }
	if hash(b) != "da-base" {
		t.Error("recalculou sem precisar")
	}
	for nome, mudar := range map[string]func(*modelo.Base){
		"tamanho":  func(b *modelo.Base) { b.Tamanho++ },
		"mtime":    func(b *modelo.Base) { b.Mtime = b.Mtime.Add(time.Microsecond) },
		"tipo":     func(b *modelo.Base) { b.Pasta = true },
		"sem etag": func(b *modelo.Base) { b.Etag = "" },
		"caminho":  func(b *modelo.Base) { b.Caminho = "Empresa/outro" },
	} {
		c := b
		mudar(&c)
		if hash(c) != somar("um") {
			t.Errorf("%s: não recalculou", nome)
		}
	}
}

func TestRecenteEhIncerto(t *testing.T) {
	p := nova(t)
	p.gravar("Empresa/a", "um")
	agora := time.Now()
	p.certo(os.Chtimes(p.em("Empresa/a"), agora, agora))
	// Mesmo igual à base: pode ter sido regravado no mesmo instante.
	p.conferir(p.varrer(p.base("Empresa/a", "velho")), nil, []string{"Empresa/a"}, 0)
	p.certo(os.Chtimes(p.em("Empresa/a"), agora, agora.Add(-3*time.Second)))
	p.conferir(p.varrer(), []string{"Empresa/a"}, nil, 0)
	// Relógio errado: uma data no futuro não prende o arquivo para sempre.
	p.certo(os.Chtimes(p.em("Empresa/a"), agora, agora.Add(time.Hour)))
	p.conferir(p.varrer(), []string{"Empresa/a"}, nil, 0)
}

func TestMudaDuranteOHash(t *testing.T) {
	for nome, mexer := range map[string]func(p pasta, c string){
		"cresce": func(p pasta, c string) { p.certo(os.WriteFile(c, []byte("maior que antes"), 0o644)) },
		"mtime":  func(p pasta, c string) { p.certo(os.WriteFile(c, []byte("dois"), 0o644)) },
		"some":   func(p pasta, c string) { p.certo(os.Remove(c)) },
		"trocado por outro igual por fora": func(p pasta, c string) {
			p.gravar("Empresa/novo.tmp", "dois")
			// No Windows não se renomeia por cima de um arquivo aberto.
			p.certo(errors.Join(os.Remove(c), os.Rename(p.em("Empresa/novo.tmp"), c)))
		},
		"vira link": func(p pasta, c string) { p.certo(errors.Join(os.Remove(c), os.Symlink("/etc/hostname", c))) },
	} {
		t.Run(nome, func(t *testing.T) {
			p := nova(t)
			p.gravar("Empresa/a", "nada")
			p.gravar("Empresa/b", "b")
			feito := false
			v, err := varrer(context.Background(), p.raiz, eu, []string{"Empresa"}, nil, func(c string) {
				if !feito {
					feito = true
					mexer(p, c)
				}
			})
			p.certo(err)
			p.conferir(v, []string{"Empresa/b"}, []string{"Empresa/a"}, 0)
		})
	}
}

func TestIlegiveis(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("depende de permissões do Unix")
	}
	p := nova(t)
	p.gravar("Empresa/fechada/dentro", "x")
	p.gravar("Empresa/fechado.txt", "x")
	p.gravar("Empresa/z", "x")
	// Da pasta sem "x" saem os nomes, mas nada abaixo pode ser aberto.
	p.gravar("Empresa/semx/dentro", "x")
	dentro := p.base("Empresa/fechada/dentro", "h")
	p.certo(errors.Join(os.Chmod(p.em("Empresa/fechada"), 0), os.Chmod(p.em("Empresa/fechado.txt"), 0), os.Chmod(p.em("Empresa/semx"), 0o600)))
	t.Cleanup(func() { os.Chmod(p.em("Empresa/fechada"), 0o755); os.Chmod(p.em("Empresa/semx"), 0o755) })
	// "dentro" está na base e não aparece, mas a pasta incerta já o cobre. Uma pasta que nunca abre
	// não conta como mudança: "sumiu" continua excluído.
	p.conferir(p.varrer(dentro, modelo.Base{ID: "s", Caminho: "Empresa/sumiu"}), []string{"Empresa/fechada/", "Empresa/semx/", "Empresa/z"},
		[]string{"Empresa/fechada", "Empresa/fechado.txt", "Empresa/semx/dentro"}, 3)
}

func TestLinksEEspeciais(t *testing.T) {
	p := nova(t)
	p.gravar("Empresa/real/a", "x")
	for link, alvo := range map[string]string{"Empresa/para-pasta": p.em("Empresa/real"), "Empresa/para-arquivo": p.em("Empresa/real/a"),
		"Empresa/quebrado": "/nao/existe", "Empresa/volta": p.raiz} {
		if err := os.Symlink(alvo, p.em(link)); err != nil {
			t.Skip("sem permissão para criar links:", err)
		}
	}
	dentro := modelo.Base{ID: "1", Caminho: "Empresa/para-pasta/a"}
	p.conferir(p.varrer(dentro), []string{"Empresa/real/", "Empresa/real/a"},
		[]string{"Empresa/para-arquivo", "Empresa/para-pasta", "Empresa/quebrado", "Empresa/volta"}, 4)
}

func TestNomesComProblema(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("o Windows não cria estes nomes")
	}
	p := nova(t)
	nfd := "Empresa/ação"
	for _, c := range []string{"Empresa/a:b", "Empresa/con/dentro", "Empresa/fim.", nfd, "Empresa/ok"} {
		p.gravar(c, "x")
	}
	p.conferir(p.varrer(), []string{"Empresa/ok"}, []string{"Empresa/a:b", nfd, "Empresa/con", "Empresa/fim."}, 4)
}

func TestSoMaiusculasDiferentes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("depende de disco que diferencie maiúsculas")
	}
	p := nova(t)
	for _, c := range []string{"Empresa/a.txt", "Empresa/A.txt", "Empresa/docs/2", "Empresa/Docs/1"} {
		p.gravar(c, "x")
	}
	p.conferir(p.varrer(), []string{"Empresa/A.txt", "Empresa/Docs/", "Empresa/Docs/1"}, []string{"Empresa/a.txt", "Empresa/docs"}, 2)
}

func TestExcluidosETrocaDeTipo(t *testing.T) {
	p := nova(t)
	p.gravar("Empresa/era-pasta", "x")
	p.gravar("Empresa/era-arquivo/novo", "x")
	base := []modelo.Base{
		{ID: "1", Caminho: "Empresa/era-pasta", Pasta: true}, {ID: "2", Caminho: "Empresa/era-pasta/dentro"},
		{ID: "3", Caminho: "Empresa/era-arquivo", Etag: "h"}, {ID: "4", Caminho: "Empresa/excluido"}, {ID: "5", Caminho: "Empresa/p/excluido"},
		{ID: "6", Caminho: "Pessoal/a"}, {ID: "7", Caminho: "Pessoal/b"}, // espaço que não foi pedido
	}
	p.conferir(p.varrer(base...), []string{"Empresa/era-arquivo/", "Empresa/era-arquivo/novo", "Empresa/era-pasta"}, []string{"Pessoal"}, 0)
}

// Um programa que salva apagando e recriando: a listagem cai no meio, e o arquivo volta depois.
func TestVoltaDepoisDaListagem(t *testing.T) {
	p := nova(t)
	p.gravar("Empresa/a", "x")
	p.gravar("Empresa/b", "x")
	b := p.base("Empresa/b", "h")
	p.certo(os.Remove(p.em("Empresa/b")))
	v, err := varrer(context.Background(), p.raiz, eu, []string{"Empresa"}, []modelo.Base{b}, func(string) { p.gravar("Empresa/b", "y") })
	p.certo(err)
	p.conferir(v, []string{"Empresa/a"}, []string{"Empresa/b"}, 0)
}

func TestSomeDepoisDaListagem(t *testing.T) {
	p := nova(t)
	p.gravar("Empresa/a", "x")
	p.gravar("Empresa/b", "x")
	p.gravar("Empresa/c/d", "x")
	b := []modelo.Base{p.base("Empresa/b", "h"), p.base("Empresa/c", ""), p.base("Empresa/c/d", "h")}
	v, err := varrer(context.Background(), p.raiz, eu, []string{"Empresa"}, b, func(string) {
		os.Remove(p.em("Empresa/b"))
		os.RemoveAll(p.em("Empresa/c"))
	})
	p.certo(err)
	p.conferir(v, []string{"Empresa/a"}, []string{"Empresa/b", "Empresa/c"}, 0)
}

// O que muda de uma pasta ainda não lida para outra já lida não aparece em nenhuma das duas.
func TestMovidoDuranteAVarredura(t *testing.T) {
	mover := func(p pasta, de, para string) { p.certo(os.Rename(p.em(de), p.em(para))) }
	for nome, caso := range map[string]struct {
		mexer    func(p pasta)
		incertos []string
	}{
		"arquivo": {func(p pasta) { mover(p, "Empresa/sub/x.txt", "Empresa/a/x.txt") },
			[]string{"Empresa/some", "Empresa/sub/x.txt"}},
		"pasta": {func(p pasta) { mover(p, "Empresa/sub/d", "Empresa/d") },
			[]string{"Empresa/some", "Empresa/sub/d"}},
		// A pasta de destino fica com a mesma data: há discos que não a atualizam.
		"sem mudar a data": {func(p pasta) {
			mover(p, "Empresa/sub/x.txt", "Empresa/a/x.txt")
			p.certo(os.Chtimes(p.em("Empresa/a"), ontem, ontem))
		}, []string{"Empresa/some", "Empresa/sub/x.txt"}},
		// Já saiu de novo quando a pasta é conferida: só a data conta.
		"de passagem": {func(p pasta) {
			mover(p, "Empresa/sub/x.txt", "Empresa/a/x.txt")
			mover(p, "Empresa/a/x.txt", "fora.txt")
		}, []string{"Empresa/some", "Empresa/sub/x.txt"}},
		"a pasta lida sumiu": {func(p pasta) {
			mover(p, "Empresa/sub/x.txt", "Empresa/a/x.txt")
			mover(p, "Empresa/a", "Empresa/sub/a")
		}, []string{"Empresa/some", "Empresa/sub/x.txt"}},
		"nada mudou": {func(pasta) {}, nil},
	} {
		t.Run(nome, func(t *testing.T) {
			p := nova(t)
			for _, c := range []string{"Empresa/a/1", "Empresa/grande.bin", "Empresa/sub/d/y.txt", "Empresa/sub/x.txt"} {
				p.gravar(c, c)
			}
			p.certo(os.Chtimes(p.em("Empresa/a"), ontem, ontem))
			base := []modelo.Base{{ID: "0", Caminho: "Empresa/some"}, p.base("Empresa/a", ""), p.base("Empresa/sub", ""),
				p.base("Empresa/sub/d", ""), p.base("Empresa/sub/d/y.txt", "y"), p.base("Empresa/sub/x.txt", "x")}
			v, err := varrer(context.Background(), p.raiz, eu, []string{"Empresa"}, base, func(c string) {
				if c == p.em("Empresa/grande.bin") && caso.mexer != nil {
					caso.mexer(p)
					caso.mexer = nil
				}
			})
			p.certo(err)
			if !reflect.DeepEqual(v.Incertos, caso.incertos) {
				t.Errorf("incertos\nveio  %q\nqueria %q", v.Incertos, caso.incertos)
			}
		})
	}
}

func TestRaizQueSumiu(t *testing.T) {
	ctx := context.Background()
	erro := func(p pasta, identidade string, espacos ...string) error {
		v, err := Varrer(ctx, p.raiz, identidade, espacos, nil)
		if err != nil && !reflect.DeepEqual(v, modelo.Varredura{}) {
			t.Error("devolveu itens junto com o erro")
		}
		return err
	}
	quer := func(err, alvo error) {
		t.Helper()
		if !errors.Is(err, alvo) {
			t.Errorf("veio %v; queria %v", err, alvo)
		}
	}
	p := nova(t)
	p.gravar("Empresa/a", "x")
	quer(erro(p, "outra", "Empresa"), ErrRaizSumiu)
	quer(erro(p, "", "Empresa"), ErrRaizSumiu)
	quer(erro(p, eu, "Empresa", "Pessoal"), ErrEspacoSumiu)
	quer(PrepararRaiz(p.raiz, "outra", nil), ErrRaizSumiu)
	// Espaço novo: preparar de novo só acrescenta.
	p.certo(PrepararRaiz(p.raiz, eu, []string{"Empresa", "Pessoal"}))
	p.certo(erro(p, eu, "Empresa", "Pessoal"))
	p.certo(os.Remove(p.em("Pessoal")))
	p.certo(os.WriteFile(p.em("Pessoal"), nil, 0o644))
	quer(erro(p, eu, "Pessoal"), ErrEspacoSumiu)
	for _, ruins := range [][]string{{"a/b"}, {""}, {".."}, {"x.tmp"}, {"Empresa", "EMPRESA"}} {
		if erro(p, eu, ruins...) == nil {
			t.Errorf("aceitou os espaços %q", ruins)
		}
	}

	// O disco sai no meio da varredura: fica a pasta de montagem, vazia.
	_, err := varrer(ctx, p.raiz, eu, []string{"Empresa"}, nil, func(string) {
		if os.Rename(p.raiz, p.raiz+"-saiu") != nil {
			// O Windows não renomeia uma pasta com arquivo aberto; sem a marca, dá no mesmo.
			p.certo(os.Remove(p.em(nomeDaMarca)))
		}
		os.MkdirAll(p.em("Empresa"), 0o755)
	})
	quer(err, ErrRaizSumiu)
	p.certo(os.RemoveAll(p.raiz))
	quer(erro(p, eu, "Empresa"), ErrRaizSumiu)
	if _, err := os.Stat(p.raiz); !errors.Is(err, os.ErrNotExist) {
		t.Error("varrer recriou a raiz")
	}
}

func TestCancelar(t *testing.T) {
	p := nova(t)
	p.gravar("Empresa/grande", strings.Repeat("x", 4<<20))
	ctx, cancelar := context.WithCancel(context.Background())
	leituras := 0
	_, err := varrer(ctx, p.raiz, eu, []string{"Empresa"}, nil, func(string) { leituras++; cancelar() })
	if !errors.Is(err, context.Canceled) || leituras != 1 {
		t.Errorf("veio %v depois de %d leituras", err, leituras)
	}
}

func TestCaminhoLongo(t *testing.T) {
	p := nova(t)
	c := "Empresa" + strings.Repeat("/"+strings.Repeat("p", 60), 8) + "/a.txt"
	p.gravar(c, "x")
	v := p.varrer()
	if n := len(v.Itens); n != 9 || v.Itens[8].Caminho != c || v.Itens[8].Hash != somar("x") {
		t.Errorf("veio %+v", v)
	}
}

func TestCincoMil(t *testing.T) {
	p := nova(t)
	for i := range 5000 {
		p.gravar(fmt.Sprintf("Empresa/p%d/%d.txt", i%50, i), fmt.Sprint(i))
	}
	var base []modelo.Base
	for _, rodada := range []string{"primeira", "com a base"} {
		inicio := time.Now()
		lidos := 0
		v, err := varrer(context.Background(), p.raiz, eu, []string{"Empresa"}, base, func(string) { lidos++ })
		p.certo(err)
		d := time.Since(inicio)
		t.Logf("%s: %v", rodada, d)
		if len(v.Itens) != 5050 || len(v.Incertos) > 0 || d > 20*time.Second || (base != nil && lidos > 0) {
			t.Fatalf("%d itens, %d incertos, %d leituras, %v", len(v.Itens), len(v.Incertos), lidos, d)
		}
		for _, l := range v.Itens {
			base = append(base, modelo.Base{ID: l.Caminho, Caminho: l.Caminho, Pasta: l.Pasta, Etag: l.Hash, Tamanho: l.Tamanho, Mtime: l.Mtime})
		}
	}
}
