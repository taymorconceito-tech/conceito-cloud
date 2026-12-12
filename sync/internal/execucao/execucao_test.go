package execucao

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"conceito-cloud/sync/internal/decisao"
	"conceito-cloud/sync/internal/espelho"
	"conceito-cloud/sync/internal/estado"
	"conceito-cloud/sync/internal/modelo"
	"conceito-cloud/sync/internal/nuvem"
	"conceito-cloud/sync/internal/servidorteste"
	"conceito-cloud/sync/internal/varredura"
)

var ctx = context.Background()

func certo(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// pc é um computador ligado à nuvem de teste.
type pc struct {
	t     testing.TB
	nome  string
	x     *Executor
	conta string
}

func novoPC(t testing.TB, s servidorteste.Servidor, nome string, conta int) *pc {
	t.Helper()
	e, err := estado.Abrir(filepath.Join(t.TempDir(), "estado.db"))
	certo(t, err)
	t.Cleanup(func() { e.Fechar() })
	c := s.Contas[conta]
	return &pc{t: t, nome: nome, conta: c.Usuario, x: &Executor{Raiz: t.TempDir(), Estado: e, Nuvem: nuvem.Novo(s.URL, c.Usuario, c.Senha)}}
}

// ciclo alcança a nuvem, varre, decide e executa uma vez.
func (p *pc) ciclo() (modelo.Plano, Resultado, error) {
	p.t.Helper()
	remotos, err := espelho.Atualizar(ctx, p.x.Nuvem, p.x.Estado)
	if err != nil {
		return modelo.Plano{}, Resultado{}, err
	}
	plano, v := p.planejar(remotos)
	r, err := p.x.Executar(ctx, plano, v)
	return plano, r, err
}

func (p *pc) planejar(remotos []modelo.Remoto) (modelo.Plano, modelo.Varredura) {
	p.t.Helper()
	guardados, err := p.x.Estado.Espacos()
	certo(p.t, err)
	var espacos []string
	for _, e := range guardados {
		espacos = append(espacos, e.Nome)
	}
	base, err := p.x.Estado.Base()
	certo(p.t, err)
	if len(base) == 0 {
		certo(p.t, varredura.PrepararRaiz(p.x.Raiz, p.conta, espacos))
	}
	v, err := varredura.Varrer(ctx, p.x.Raiz, p.conta, espacos, base)
	certo(p.t, err)
	return decisao.Decidir(base, v, remotos, decisao.Opcoes{Usuario: p.nome, Agora: time.Date(2026, 12, 12, 10, 30, 0, 0, time.UTC)}), v
}

// sincronizar roda um ciclo que não pode pular nada e confere que o seguinte não tem o que fazer.
func (p *pc) sincronizar() modelo.Plano {
	p.t.Helper()
	plano, r, err := p.ciclo()
	certo(p.t, err)
	if len(r.Puladas) > 0 {
		p.t.Fatalf("%s pulou %+v", p.nome, r.Puladas)
	}
	p.quieto()
	return plano
}

func (p *pc) quieto() {
	p.t.Helper()
	plano, _, err := p.ciclo()
	certo(p.t, err)
	if len(plano.Acoes) > 0 {
		p.t.Fatalf("%s ainda tinha o que fazer: %+v", p.nome, plano.Acoes)
	}
}

func (p *pc) abs(c string) string { return filepath.Join(p.x.Raiz, filepath.FromSlash(c)) }

var relogio = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// escrever data o arquivo no passado: a varredura espera 2 s por arquivos recém-gravados.
func (p *pc) escrever(c, texto string) {
	p.t.Helper()
	certo(p.t, os.MkdirAll(filepath.Dir(p.abs(c)), 0o755))
	certo(p.t, os.WriteFile(p.abs(c), []byte(texto), 0o644))
	relogio = relogio.Add(time.Minute)
	certo(p.t, os.Chtimes(p.abs(c), relogio, relogio))
}

func (p *pc) mover(de, para string) { p.t.Helper(); certo(p.t, os.Rename(p.abs(de), p.abs(para))) }
func (p *pc) apagar(c string)       { p.t.Helper(); certo(p.t, os.RemoveAll(p.abs(c))) }

// arvore é "caminho=conteúdo" de cada arquivo e "caminho/" de cada pasta.
func (p *pc) arvore() []string {
	p.t.Helper()
	var r []string
	certo(p.t, filepath.WalkDir(p.x.Raiz, func(abs string, d fs.DirEntry, err error) error {
		if err != nil || abs == p.x.Raiz {
			return err
		}
		c, _ := filepath.Rel(p.x.Raiz, abs)
		if strings.HasPrefix(c, modelo.PrefixoInterno) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			r = append(r, c+"/")
			return nil
		}
		b, err := os.ReadFile(abs)
		r = append(r, c+"="+string(b))
		return err
	}))
	return r
}

func (p *pc) tem(quer ...string) {
	p.t.Helper()
	veio := p.arvore()
	quer = append(quer, "Empresa/", "Pessoal/")
	slices.Sort(quer)
	slices.Sort(veio)
	if !slices.Equal(veio, quer) {
		p.t.Fatalf("%s tem\n  %s\nem vez de\n  %s", p.nome, strings.Join(veio, "\n  "), strings.Join(quer, "\n  "))
	}
}

func tipos(p modelo.Plano) string {
	var r []string
	for _, a := range p.Acoes {
		r = append(r, string(a.Tipo))
	}
	return strings.Join(r, " ")
}

func (p *pc) excluidos() []string {
	achados, _ := filepath.Glob(filepath.Join(p.x.Raiz, pastaDosExcluidos, "*", "*"))
	var r []string
	for _, a := range achados {
		r = append(r, filepath.Base(a))
	}
	return r
}

func TestDoisComputadores(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	b.sincronizar()

	// Novos, com pastas, vazio e acento, de um para o outro; o pessoal fica só com o dono.
	a.escrever("Empresa/Contratos/2026/ação.txt", "um")
	data := relogio
	a.escrever("Empresa/vazio.txt", "")
	a.escrever("Pessoal/segredo.txt", "meu")
	certo(t, os.Mkdir(a.abs("Empresa/Só pasta"), 0o755))
	a.sincronizar()
	b.sincronizar()
	b.tem("Empresa/Contratos/", "Empresa/Contratos/2026/", "Empresa/Contratos/2026/ação.txt=um", "Empresa/vazio.txt=", "Empresa/Só pasta/")
	info, err := os.Stat(b.abs("Empresa/Contratos/2026/ação.txt"))
	certo(t, err)
	if !info.ModTime().Equal(data) {
		t.Error("a data não acompanhou o arquivo:", info.ModTime())
	}

	// Edição.
	b.escrever("Empresa/Contratos/2026/ação.txt", "dois")
	b.sincronizar()
	a.sincronizar()

	// Renomear e mover, pasta e arquivo, é movimento nos dois lados, e não transferência.
	a.mover("Empresa/Contratos", "Empresa/Papéis")
	if veio := tipos(a.sincronizar()); veio != "mover-remoto" {
		t.Error("renomear a pasta virou", veio)
	}
	if veio := tipos(b.sincronizar()); veio != "mover-local" {
		t.Error("a pasta renomeada virou", veio)
	}
	b.mover("Empresa/Papéis/2026/ação.txt", "Empresa/Só pasta/b.txt")
	b.sincronizar()
	a.sincronizar()
	a.tem("Empresa/Papéis/", "Empresa/Papéis/2026/", "Empresa/vazio.txt=", "Empresa/Só pasta/", "Empresa/Só pasta/b.txt=dois", "Pessoal/segredo.txt=meu")

	// Só maiúsculas, com uma edição junto.
	a.mover("Empresa/Só pasta/b.txt", "Empresa/Só pasta/B.txt")
	a.escrever("Empresa/Só pasta/B.txt", "três")
	a.sincronizar()
	b.sincronizar()

	// De um espaço para outro, com o que há dentro.
	a.mover("Empresa/Só pasta", "Pessoal/Só pasta")
	a.sincronizar()
	b.sincronizar()
	b.tem("Empresa/Papéis/", "Empresa/Papéis/2026/", "Empresa/vazio.txt=")
	a.mover("Pessoal/Só pasta", "Empresa/Só pasta")
	a.sincronizar()
	b.sincronizar()

	// Exclusão: aqui vai para a nuvem; lá, o arquivo sai da pasta mas fica guardado.
	b.apagar("Empresa/Papéis")
	b.apagar("Empresa/Só pasta/B.txt")
	b.sincronizar()
	a.escrever("Empresa/Papéis/2026/Thumbs.db", "lixo") // não impede a pasta de sair
	a.sincronizar()
	a.tem("Empresa/vazio.txt=", "Empresa/Só pasta/", "Pessoal/segredo.txt=meu")
	b.tem("Empresa/vazio.txt=", "Empresa/Só pasta/")
	if veio := a.excluidos(); !slices.Contains(veio, "B.txt") || !slices.Contains(veio, "Papéis") && !slices.Contains(veio, "2026") {
		t.Error("guardou", veio)
	}
}

func TestConflitos(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	for _, n := range []string{"os dois", "edita apaga", "apaga edita", "iguais"} {
		a.escrever("Empresa/"+n+".txt", "antes "+n)
	}
	a.sincronizar()
	b.sincronizar()

	a.escrever("Empresa/os dois.txt", "da Ana")
	b.escrever("Empresa/os dois.txt", "do Beto")
	a.escrever("Empresa/edita apaga.txt", "editado")
	b.apagar("Empresa/edita apaga.txt")
	a.apagar("Empresa/apaga edita.txt")
	b.escrever("Empresa/apaga edita.txt", "editado")
	a.escrever("Empresa/iguais.txt", "mesmo")
	b.escrever("Empresa/iguais.txt", "mesmo")
	a.escrever("Empresa/novo.txt", "novo da Ana")
	b.escrever("Empresa/novo.txt", "novo do Beto")
	a.sincronizar()
	b.sincronizar()
	a.sincronizar()
	quer := []string{
		"Empresa/os dois.txt=da Ana", "Empresa/os dois (conflito de Beto 2026-12-12 1030).txt=do Beto",
		"Empresa/edita apaga.txt=editado", "Empresa/apaga edita.txt=editado", "Empresa/iguais.txt=mesmo",
		"Empresa/novo.txt=novo da Ana", "Empresa/novo (conflito de Beto 2026-12-12 1030).txt=novo do Beto",
	}
	a.tem(quer...)
	b.tem(quer...)
}

// O que muda entre a decisão e a ação, em cada lado, é pulado sem perda e se resolve depois.
func TestMudancaNoMeio(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	nomes := []string{"baixar", "baixar-novo", "enviar", "excluir-local", "excluir-remoto", "mover-local", "mover-remoto"}
	for _, n := range nomes {
		if n != "baixar-novo" {
			a.escrever("Empresa/"+n, "antes "+n)
		}
	}
	a.sincronizar()
	b.sincronizar()
	a.escrever("Empresa/baixar", "nuvem baixar")
	a.escrever("Empresa/baixar-novo", "nuvem baixar-novo")
	a.apagar("Empresa/excluir-local")
	a.mover("Empresa/mover-local", "Empresa/movido-a")
	a.sincronizar()
	b.escrever("Empresa/enviar", "Beto enviar")
	b.apagar("Empresa/excluir-remoto")
	b.mover("Empresa/mover-remoto", "Empresa/movido-b")

	var uma sync.Once
	b.x.antes = func(modelo.Acao) {
		uma.Do(func() {
			for _, n := range []string{"baixar", "baixar-novo", "enviar", "excluir-local", "mover-local"} {
				b.escrever("Empresa/"+n, "no meio "+n)
			}
			for _, n := range []string{"excluir-remoto", "mover-remoto"} {
				a.escrever("Empresa/"+n, "no meio "+n)
			}
			a.sincronizar()
		})
	}
	_, r, err := b.ciclo()
	certo(t, err)
	if len(r.Puladas) < 7 {
		t.Errorf("só pulou %+v", r.Puladas)
	}
	for _, p := range r.Puladas {
		if !p.Passageira() {
			t.Error("não parece passageira:", p.Acao.Tipo, p.Err)
		}
	}
	for range 3 {
		_, _, err := b.ciclo()
		certo(t, err)
		_, _, err = a.ciclo()
		certo(t, err)
	}
	a.quieto()
	b.quieto()
	daqui, deLa := strings.Join(a.arvore(), "\n"), strings.Join(b.arvore(), "\n")
	for _, n := range []string{"nuvem baixar", "no meio baixar", "nuvem baixar-novo", "no meio baixar-novo", "no meio enviar",
		"no meio excluir-local", "no meio excluir-remoto", "no meio mover-local", "no meio mover-remoto"} {
		if !strings.Contains(daqui+"\n", "="+n+"\n") || !strings.Contains(deLa+"\n", "="+n+"\n") {
			t.Errorf("perdeu %q\n%s", n, deLa)
		}
	}
}

// Parar depois de qualquer ação, sem registrá-la ou registrando, não perde nem duplica.
func TestInterrompido(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	b.x.Paralelo = 1
	b.sincronizar()
	for k := range 12 {
		p := fmt.Sprintf("Empresa/%d/", k)
		for _, n := range []string{"edita", "apaga", "move"} {
			a.escrever(p+"a/"+n, p+n)
		}
		a.sincronizar()
		b.sincronizar()
		a.escrever(p+"a/edita", p+"editado")
		a.mover(p+"a", p+"c")
		a.apagar(p + "c/apaga")
		a.escrever(p+"novo", p+"novo")
		a.sincronizar()
		b.escrever(p+"meu", p+"meu")
		b.mover(p+"a/move", p+"movido")

		parado, cancelar := context.WithCancel(ctx)
		n := 0
		b.x.antes = func(modelo.Acao) {
			if n++; n > k {
				cancelar()
			}
		}
		remotos, err := espelho.Atualizar(ctx, b.x.Nuvem, b.x.Estado)
		certo(t, err)
		plano, v := b.planejar(remotos)
		if _, err := b.x.Executar(parado, plano, v); err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		cancelar()
		b.x.antes = nil
		b.sincronizar()
		a.sincronizar()
		for _, pc := range []*pc{a, b} {
			var veio []string
			for _, l := range pc.arvore() {
				if strings.HasPrefix(l, p) && !strings.HasSuffix(l, "/") {
					veio = append(veio, strings.TrimPrefix(l, p))
				}
			}
			slices.Sort(veio)
			quer := []string{"c/edita=" + p + "editado", "meu=" + p + "meu", "movido=" + p + "move", "novo=" + p + "novo"}
			if !slices.Equal(veio, quer) {
				t.Fatalf("parando após %d: %s tem %q", k, pc.nome, veio)
			}
		}
	}
}

func TestSemConexaoPara(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a := novoPC(t, s, "Ana", 0)
	a.escrever("Empresa/a", "1")
	a.sincronizar()
	a.apagar("Empresa/a")
	a.escrever("Empresa/b", "2")
	remotos, err := espelho.Atualizar(ctx, a.x.Nuvem, a.x.Estado)
	certo(t, err)
	plano, v := a.planejar(remotos)
	certaNuvem := a.x.Nuvem
	a.x.Nuvem = nuvem.Novo("http://127.0.0.1:1", "x", "y")
	curto, cancelar := context.WithTimeout(ctx, 3*time.Second)
	defer cancelar()
	plano.Acoes = slices.DeleteFunc(plano.Acoes, func(a modelo.Acao) bool { return a.Tipo != modelo.ExcluirRemoto })
	if _, err := a.x.Executar(curto, plano, v); !errors.Is(err, nuvem.ErrSemConexao) {
		t.Fatal("devia parar sem conexão:", err)
	}
	if _, err := espelho.Atualizar(curto, a.x.Nuvem, a.x.Estado); !errors.Is(err, nuvem.ErrSemConexao) {
		t.Fatal(err)
	}
	a.x.Nuvem = certaNuvem
	a.sincronizar() // a base voltou, e a exclusão continua valendo
	a.tem("Empresa/b=2")
}

// Um link no meio do caminho não leva nada para fora da pasta.
func TestNaoSaiDaPasta(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	a.escrever("Empresa/p/x", "1")
	a.sincronizar()
	b.sincronizar()
	a.escrever("Empresa/p/x", "2")
	a.escrever("Empresa/p/novo", "3")
	a.sincronizar()
	fora := t.TempDir()
	b.x.Paralelo = 1
	b.x.antes = func(modelo.Acao) {
		if _, err := os.Readlink(b.abs("Empresa/p")); err != nil {
			b.mover("Empresa/p", "Empresa/q")
			certo(t, os.Symlink(fora, b.abs("Empresa/p")))
		}
	}
	_, r, err := b.ciclo()
	certo(t, err)
	if len(r.Puladas) != 2 {
		t.Errorf("%+v", r)
	}
	if e, _ := os.ReadDir(fora); len(e) > 0 {
		t.Error("gravou fora da pasta:", e)
	}
}

// A nuvem trocada por um backup mais antigo: o registro anda para trás, e a árvore é relida.
func TestRegistroAndaParaTras(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a := novoPC(t, s, "Ana", 0)
	a.escrever("Empresa/p/a", "1")
	a.sincronizar()
	certo(t, a.x.Estado.GravarPosicao(1<<40))
	certo(t, a.x.Estado.SubstituirArvore(espacoDe(t, a, "Empresa"), nil))
	if p := tipos(a.sincronizar()); strings.Trim(strings.ReplaceAll(p, "registrar", ""), " ") != "" { // só confere de novo
		t.Error(p)
	}
	a.quieto()
	if p, _, _ := a.x.Estado.Posicao(); p >= 1<<40 {
		t.Error("ficou na posição", p)
	}
}

func espacoDe(t *testing.T, p *pc, nome string) string {
	es, err := p.x.Estado.Espacos()
	certo(t, err)
	for _, e := range es {
		if e.Nome == nome {
			return e.ID
		}
	}
	t.Fatal("sem o espaço", nome)
	return ""
}

// Pasta restaurada ou copiada na nuvem vem numa linha só do registro.
func TestPastaInteiraPelaNuvem(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	a.escrever("Pessoal/p/q/a", "1")
	a.escrever("Pessoal/p/b", "2")
	a.sincronizar()
	b.sincronizar()
	arv, err := espelho.Carregar(a.x.Estado)
	certo(t, err)
	onde, _ := arv.Pasta("Pessoal/p")
	empresa, _ := arv.Pasta("Empresa")
	_, err = a.x.Nuvem.Mover(ctx, onde.PastaID, empresa, "veio")
	certo(t, err)
	b.sincronizar()
	b.tem("Empresa/veio/", "Empresa/veio/q/", "Empresa/veio/q/a=1", "Empresa/veio/b=2")
	if veio := tipos(a.sincronizar()); veio != "mover-local" {
		t.Error("virou", veio)
	}
}

func TestLimpar(t *testing.T) {
	raiz := t.TempDir()
	agora := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	for _, n := range []string{"velho", "recente"} {
		certo(t, os.WriteFile(filepath.Join(raiz, n), nil, 0o644))
		certo(t, descartar(raiz, filepath.Join(raiz, n)))
	}
	guardados, _ := os.ReadDir(filepath.Join(raiz, pastaDosExcluidos))
	for k, nome := range []string{"20261101-000000-1", "20261201-000000-1"} {
		certo(t, os.Rename(filepath.Join(raiz, pastaDosExcluidos, guardados[k].Name()), filepath.Join(raiz, pastaDosExcluidos, nome)))
	}
	certo(t, os.WriteFile(filepath.Join(raiz, modelo.PrefixoInterno+"-123.tmp"), nil, 0o644))
	certo(t, os.WriteFile(filepath.Join(raiz, modelo.PrefixoInterno+"-raiz"), nil, 0o644))
	certo(t, os.WriteFile(filepath.Join(raiz, "meu.tmp"), nil, 0o644))
	certo(t, Limpar(raiz, agora))
	var veio []string
	for _, padrao := range []string{"*", pastaDosExcluidos + "/*"} {
		achados, _ := filepath.Glob(filepath.Join(raiz, padrao))
		for _, a := range achados {
			veio = append(veio, filepath.Base(a))
		}
	}
	slices.Sort(veio)
	quer := []string{pastaDosExcluidos, modelo.PrefixoInterno + "-raiz", "20261201-000000-1", "meu.tmp"}
	slices.Sort(quer)
	if !slices.Equal(veio, quer) {
		t.Errorf("ficou %q", veio)
	}
}

func TestEnvioLongoContinua(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a := novoPC(t, s, "Ana", 0)
	texto := strings.Repeat("0123456789abcdef", 2<<20) // 32 MiB
	a.escrever("Empresa/grande", texto)
	remotos, err := espelho.Atualizar(ctx, a.x.Nuvem, a.x.Estado)
	certo(t, err)
	plano, v := a.planejar(remotos)
	parado, cancelar := context.WithCancel(ctx)
	go func() {
		for range 2000 {
			if _, tem, _ := a.x.Estado.Envio("Empresa/grande"); tem {
				break
			}
			time.Sleep(time.Millisecond)
		}
		cancelar()
	}()
	_, err = a.x.Executar(parado, plano, v)
	_, tem, _ := a.x.Estado.Envio("Empresa/grande")
	if err != nil && !tem {
		t.Error("não guardou por onde continuar")
	}
	a.sincronizar()
	if _, tem, _ := a.x.Estado.Envio("Empresa/grande"); tem {
		t.Error("o envio acabou e continua guardado")
	}
	h := sha256.Sum256([]byte(texto))
	base, _ := a.x.Estado.Base()
	if len(base) != 1 || base[0].Etag != hex.EncodeToString(h[:]) {
		t.Errorf("%+v", base)
	}
}

// A pessoa salva o arquivo enquanto a versão da nuvem está descendo.
func TestSalvoDuranteODownload(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	a.escrever("Empresa/x", "antes")
	a.sincronizar()
	b.sincronizar()
	a.escrever("Empresa/x", "nuvem")
	a.escrever("Empresa/y", "nuvem y")
	a.sincronizar()

	destino, _ := url.Parse(s.URL)
	meio := httputil.NewSingleHostReverseProxy(destino)
	var uma sync.Once
	rede := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if strings.HasSuffix(q.URL.Path, "/conteudo") {
			uma.Do(func() { b.escrever("Empresa/x", "meu"); b.escrever("Empresa/y", "meu y") })
		}
		meio.ServeHTTP(w, q)
	}))
	defer rede.Close()
	b.x.Nuvem = nuvem.Novo(rede.URL, s.Contas[1].Usuario, s.Contas[1].Senha)
	_, r, err := b.ciclo()
	certo(t, err)
	if len(r.Puladas) != 2 {
		t.Errorf("%+v", r)
	}
	b.tem("Empresa/x=meu", "Empresa/y=meu y")
	b.sincronizar()
	b.tem("Empresa/x=nuvem", "Empresa/x (conflito de Beto 2026-12-12 1030)=meu", "Empresa/y=nuvem y", "Empresa/y (conflito de Beto 2026-12-12 1030)=meu y")
}

// Um programa que salva apagando e recriando: o arquivo volta depois de a varredura não o ver.
func TestVoltouAntesDeExcluir(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a := novoPC(t, s, "Ana", 0)
	a.escrever("Empresa/x", "antes")
	a.sincronizar()
	a.apagar("Empresa/x")
	a.x.antes = func(modelo.Acao) { a.escrever("Empresa/x", "depois") }
	_, r, err := a.ciclo()
	certo(t, err)
	if len(r.Puladas) != 1 {
		t.Errorf("%+v", r)
	}
	a.x.antes = nil
	if veio := tipos(a.sincronizar()); veio != "enviar" {
		t.Error("virou", veio)
	}
}

// Há programas que mudam o arquivo e devolvem a data (cofres do VeraCrypt, por exemplo). A varredura
// não vê, mas a versão da nuvem não pode passar por cima.
func TestMudouSemMudarData(t *testing.T) {
	s := servidorteste.Iniciar(t)
	a, b := novoPC(t, s, "Ana", 0), novoPC(t, s, "Beto", 1)
	a.escrever("Empresa/cofre", "um")
	a.sincronizar()
	b.sincronizar()
	info, err := os.Stat(b.abs("Empresa/cofre"))
	certo(t, err)
	certo(t, os.WriteFile(b.abs("Empresa/cofre"), []byte("B!"), 0o644))
	certo(t, os.Chtimes(b.abs("Empresa/cofre"), info.ModTime(), info.ModTime()))
	a.escrever("Empresa/cofre", "da Ana")
	a.sincronizar()
	_, _, err = b.ciclo()
	certo(t, err)
	b.tem("Empresa/cofre=B!")
	b.sincronizar()
	b.tem("Empresa/cofre=da Ana", "Empresa/cofre (conflito de Beto 2026-12-12 1030)=B!")
}
