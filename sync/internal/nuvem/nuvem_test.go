package nuvem

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"conceito-cloud/sync/internal/servidorteste"
)

// rede fica entre o cliente e a nuvem e derruba conexões quando o teste pede.
type rede struct {
	*httptest.Server
	// antes devolve true se já tratou (ou cortou) o pedido.
	antes func(http.ResponseWriter, *http.Request) bool
	trava sync.Mutex
	// cortarResposta corta a resposta depois de tantos bytes, se maior que zero.
	cortarResposta func(*http.Request) int64
}

func novaRede(t *testing.T, destino string) *rede {
	u, _ := url.Parse(destino)
	r := &rede{}
	p := httputil.NewSingleHostReverseProxy(u)
	p.ErrorLog = nil
	p.ErrorHandler = func(http.ResponseWriter, *http.Request, error) { panic(http.ErrAbortHandler) }
	p.ModifyResponse = func(res *http.Response) error {
		if r.cortarResposta != nil {
			if n := r.cortarResposta(res.Request); n > 0 {
				res.Body = io.NopCloser(io.MultiReader(io.LimitReader(res.Body, n), falha{}))
			}
		}
		return nil
	}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if !r.tratar(w, q) {
			p.ServeHTTP(w, q)
		}
	}))
	r.Server.Config.ErrorLog = nil
	t.Cleanup(r.Close)
	return r
}

// Um pedido cortado ainda pode estar terminando quando o teste troca o gancho.
func (r *rede) tratar(w http.ResponseWriter, q *http.Request) bool {
	r.trava.Lock()
	defer r.trava.Unlock()
	return r.antes != nil && r.antes(w, q)
}

func (r *rede) definir(antes func(http.ResponseWriter, *http.Request) bool) {
	r.trava.Lock()
	defer r.trava.Unlock()
	r.antes = antes
}

type falha struct{}

func (falha) Read([]byte) (int, error) { return 0, errors.New("caiu") }

func cair() { panic(http.ErrAbortHandler) }

var ctx = context.Background()

func rapido(c *Cliente) *Cliente {
	c.pedaco = 1 << 20
	c.espera = func(int) time.Duration { return 10 * time.Millisecond }
	return c
}

func hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func aleatorio(n int) []byte { b := make([]byte, n); _, _ = rand.Read(b); return b }

func feito[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestContraANuvem(t *testing.T) {
	s := servidorteste.Iniciar(t)
	r := novaRede(t, s.URL)
	c := rapido(Novo(r.URL, s.Contas[0].Usuario, s.Contas[0].Senha))
	mtime := time.UnixMilli(1700000000000)

	espacos := feito[[]Espaco](t)(c.Espacos(ctx))
	if len(espacos) != 2 || espacos[0].Nome != "Empresa" {
		t.Fatalf("espaços: %+v", espacos)
	}
	raiz := Local{EspacoID: espacos[0].ID}

	enviar := func(t *testing.T, nome string, b []byte, e Envio) (Enviado, error) {
		t.Helper()
		e.Nome, e.Tamanho, e.Mtime = nome, int64(len(b)), mtime
		if e.Destino.EspacoID == "" {
			e.Destino = raiz
		}
		return c.Enviar(ctx, bytes.NewReader(b), e)
	}
	baixar := func(t *testing.T, id string) ([]byte, Baixado, error) {
		t.Helper()
		f := feito[*os.File](t)(os.Create(filepath.Join(t.TempDir(), "x")))
		defer f.Close()
		b, err := c.Baixar(ctx, id, f)
		got, _ := os.ReadFile(f.Name())
		return got, b, err
	}

	t.Run("envia, lista, baixa e vê as mudanças", func(t *testing.T) {
		desde, geracao, err := c.PosicaoAtual(ctx)
		if err != nil || geracao == "" {
			t.Fatal(geracao, err)
		}
		dados := aleatorio(2<<20 + 5)
		e := feito[Enviado](t)(enviar(t, "ação & cia.bin", dados, Envio{}))
		if !e.Criado || e.Etag != hash(dados) {
			t.Fatalf("%+v", e)
		}
		i := feito[Item](t)(c.Item(ctx, e.ItemID))
		if i.Nome != "ação & cia.bin" || i.Tamanho != int64(len(dados)) || !i.Mtime.Equal(mtime) || i.PastaID != "" {
			t.Fatalf("%+v", i)
		}
		got, b, err := baixar(t, e.ItemID)
		if err != nil || !bytes.Equal(got, dados) || b.Etag != e.Etag || !b.Mtime.Equal(mtime) {
			t.Fatalf("%+v %v", b, err)
		}

		pasta := feito[Item](t)(c.CriarPasta(ctx, raiz, "Contratos"))
		movido := feito[Item](t)(c.Mover(ctx, e.ItemID, Local{raiz.EspacoID, pasta.ID}, "novo.bin"))
		if movido.PastaID != pasta.ID || movido.Nome != "novo.bin" {
			t.Fatalf("%+v", movido)
		}
		dentro := feito[[]Item](t)(c.Listar(ctx, Local{raiz.EspacoID, pasta.ID}))
		if len(dentro) != 1 || dentro[0].ID != e.ItemID {
			t.Fatalf("%+v", dentro)
		}
		feito[Item](t)(c.Mover(ctx, e.ItemID, raiz, "novo.bin")) // de volta à raiz
		if err := c.Excluir(ctx, e.ItemID, hash(nil)); !TemStatus(err, 412) {
			t.Fatalf("excluiu algo que mudou: %v", err)
		}
		if err := c.Excluir(ctx, e.ItemID, e.Etag); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Item(ctx, e.ItemID); !TemStatus(err, 404) {
			t.Fatalf("%v", err)
		}
		m, nova, err := c.Mudancas(ctx, desde, geracao)
		var tipos []string
		for _, x := range m {
			tipos = append(tipos, x.Tipo)
		}
		if err != nil || strings.Join(tipos, " ") != "create create move move delete" || nova <= desde {
			t.Fatalf("%v %v %v", tipos, nova, err)
		}
	})

	t.Run("arquivo vazio", func(t *testing.T) {
		e := feito[Enviado](t)(enviar(t, "vazio", nil, Envio{}))
		if got, _, err := baixar(t, e.ItemID); err != nil || len(got) != 0 {
			t.Fatal(got, err)
		}
	})

	t.Run("não passa por cima de edição que não viu", func(t *testing.T) {
		e := feito[Enviado](t)(enviar(t, "disputa", []byte("um"), Envio{}))
		if _, err := enviar(t, "disputa", []byte("dois"), Envio{}); !TemStatus(err, 412) {
			t.Fatalf("criou por cima: %v", err)
		}
		feito[Enviado](t)(enviar(t, "disputa", []byte("dois"), Envio{Esperada: e.Etag}))
		if _, err := enviar(t, "disputa", []byte("tres"), Envio{Esperada: e.Etag}); !TemStatus(err, 412) {
			t.Fatalf("substituiu outra edição: %v", err)
		}
		if got, _, _ := baixar(t, e.ItemID); string(got) != "dois" {
			t.Fatalf("%s", got)
		}
	})

	t.Run("envio retoma depois de quedas", func(t *testing.T) {
		dados := aleatorio(4 << 20)
		var patches int
		r.definir(func(w http.ResponseWriter, q *http.Request) bool {
			if q.Method == "PATCH" {
				if patches++; patches == 2 || patches == 4 {
					_, _ = io.CopyN(io.Discard, q.Body, 1000)
					cair()
				}
			}
			return false
		})
		defer r.definir(nil)
		e := feito[Enviado](t)(enviar(t, "quedas.bin", dados, Envio{}))
		if e.Etag != hash(dados) || patches != 6 {
			t.Fatalf("%+v em %d pedaços", e, patches)
		}
	})

	t.Run("a última resposta se perde e o resultado aparece mesmo assim", func(t *testing.T) {
		dados := aleatorio(1000)
		alvo, _ := url.Parse(s.URL)
		perdeu := false
		r.definir(func(w http.ResponseWriter, q *http.Request) bool {
			if q.Method != "PATCH" || perdeu {
				return false
			}
			perdeu = true
			httputil.NewSingleHostReverseProxy(alvo).ServeHTTP(httptest.NewRecorder(), q)
			cair()
			return true
		})
		defer r.definir(nil)
		e := feito[Enviado](t)(enviar(t, "perdida", dados, Envio{}))
		if i := feito[Item](t)(c.Item(ctx, e.ItemID)); !perdeu || i.Etag != hash(dados) {
			t.Fatalf("%+v", i)
		}
	})

	t.Run("continua um envio de outra execução, e recomeça se ele sumiu", func(t *testing.T) {
		dados := aleatorio(3 << 20)
		var endereco string
		anotar := func(e string) { endereco = e }
		patches := 0
		fora := false
		r.definir(func(w http.ResponseWriter, q *http.Request) bool {
			if q.Method == "PATCH" {
				patches++
			}
			if fora = fora || patches == 2; fora {
				cair()
			}
			return false
		})
		_, err := enviar(t, "longo.bin", dados, Envio{AoCriar: anotar})
		if !errors.Is(err, ErrSemConexao) || endereco == "" {
			t.Fatalf("%v %q", err, endereco)
		}
		r.definir(nil)
		patches = 0
		r.definir(func(w http.ResponseWriter, q *http.Request) bool {
			if q.Method == "PATCH" {
				patches++
			}
			return false
		})
		defer r.definir(nil)
		e := feito[Enviado](t)(enviar(t, "longo.bin", dados, Envio{Endereco: endereco}))
		if e.Etag != hash(dados) || patches != 2 {
			t.Fatalf("%+v em %d pedaços", e, patches)
		}
		outro := feito[Enviado](t)(enviar(t, "outro.bin", dados,
			Envio{Endereco: rotaEnvios + "/00000000-0000-4000-8000-000000000000"}))
		if outro.Etag != hash(dados) {
			t.Fatalf("%+v", outro)
		}
	})

	t.Run("download retoma depois de quedas", func(t *testing.T) {
		dados := aleatorio(3 << 20)
		e := feito[Enviado](t)(enviar(t, "baixar.bin", dados, Envio{}))
		cortes := 0
		r.cortarResposta = func(q *http.Request) int64 {
			if cortes++; cortes <= 2 {
				return 1 << 20
			}
			return 0
		}
		defer func() { r.cortarResposta = nil }()
		got, _, err := baixar(t, e.ItemID)
		if err != nil || !bytes.Equal(got, dados) || cortes != 3 {
			t.Fatalf("%d bytes, %d pedidos, %v", len(got), cortes, err)
		}
	})

	t.Run("arquivo trocado no meio do download não vira mistura", func(t *testing.T) {
		e := feito[Enviado](t)(enviar(t, "troca.bin", aleatorio(2<<20), Envio{}))
		cortou := false
		r.cortarResposta = func(q *http.Request) int64 {
			if cortou || q.Method != "GET" {
				return 0
			}
			cortou = true
			direto := rapido(Novo(s.URL, s.Contas[0].Usuario, s.Contas[0].Senha))
			b := aleatorio(2 << 20)
			_, err := direto.Enviar(ctx, bytes.NewReader(b), Envio{
				Destino: raiz, Nome: "troca.bin", Tamanho: int64(len(b)), Mtime: mtime, Esperada: e.Etag})
			if err != nil {
				t.Error(err)
			}
			return 1 << 20
		}
		defer func() { r.cortarResposta = nil }()
		if _, _, err := baixar(t, e.ItemID); !errors.Is(err, ErrMudou) {
			t.Fatalf("%v", err)
		}
	})

	t.Run("lista pastas com mais de uma página", func(t *testing.T) {
		pasta := feito[Item](t)(c.CriarPasta(ctx, raiz, "Muitos"))
		l := Local{raiz.EspacoID, pasta.ID}
		for i := range 501 {
			feito[Item](t)(c.CriarPasta(ctx, l, "p"+hash([]byte{byte(i), byte(i >> 8)})[:20]))
		}
		if n := len(feito[[]Item](t)(c.Listar(ctx, l))); n != 501 {
			t.Fatal(n)
		}
		// A segunda página falha: erro, e não meia lista.
		r.definir(func(w http.ResponseWriter, q *http.Request) bool {
			if q.URL.Query().Has("cursor") {
				cair()
			}
			return false
		})
		defer r.definir(nil)
		if itens, err := c.Listar(ctx, l); !errors.Is(err, ErrSemConexao) || itens != nil {
			t.Fatal(len(itens), err)
		}
	})

	t.Run("senha errada", func(t *testing.T) {
		if _, err := Novo(s.URL, s.Contas[1].Usuario, "x").Quem(ctx); !TemStatus(err, 401) || errors.Is(err, ErrSemConexao) {
			t.Fatal(err)
		}
	})
}

// O que não é resposta da nossa api conta como falta de conexão, nunca como "não existe".
func TestRespostasDeTerceiros(t *testing.T) {
	var responder http.HandlerFunc
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { responder(w, r) }))
	defer s.Close()
	c := rapido(Novo(s.URL, "a@b.c", "x"))
	for nome, r := range map[string]http.HandlerFunc{
		"nginx sem a api": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "<html>", 502) },
		"portal de wi-fi": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>entre</html>") },
		"json alheio":     func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{}") },
	} {
		responder = r
		_, e1 := c.Quem(ctx)
		_, e2 := c.Listar(ctx, Local{EspacoID: "e"})
		_, _, e3 := c.Mudancas(ctx, 1, "g")
		for _, err := range []error{e1, e2, e3} {
			if !errors.Is(err, ErrSemConexao) {
				t.Errorf("%s: %v", nome, err)
			}
		}
	}

	outro := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("seguiu o redirecionamento")
	}))
	defer outro.Close()
	responder = func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, outro.URL, http.StatusFound) }
	if _, err := c.Quem(ctx); err == nil {
		t.Error("aceitou um redirecionamento")
	}

	cancelado, cancelar := context.WithCancel(ctx)
	cancelar()
	if _, err := c.Quem(cancelado); !errors.Is(err, context.Canceled) || errors.Is(err, ErrSemConexao) {
		t.Errorf("cancelado: %v", err)
	}
}

type arquivoRuim struct{}

func (arquivoRuim) ReadAt([]byte, int64) (int, error) { return 0, os.ErrPermission }

func TestErroDoArquivoLocalNaoEFaltaDeConexao(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			w.Header().Set("Location", rotaEnvios+"/1")
			w.WriteHeader(201)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	defer s.Close()
	_, err := rapido(Novo(s.URL, "a", "b")).Enviar(ctx, arquivoRuim{}, Envio{Nome: "x", Tamanho: 10})
	if !errors.Is(err, os.ErrPermission) || errors.Is(err, ErrSemConexao) {
		t.Fatal(err)
	}
}
