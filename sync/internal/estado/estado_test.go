package estado

import (
	"database/sql"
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

func abrir(t *testing.T) (*Estado, string) {
	t.Helper()
	// Nome com tudo o que atrapalha num endereço file:.
	nome := "José 100% #1?a=b"
	if runtime.GOOS == "windows" {
		nome = "José 100% #1&a=b" // lá não existe pasta com ?
	}
	caminho := filepath.Join(t.TempDir(), nome, "estado.db")
	return reabrir(t, caminho), caminho
}

func reabrir(t *testing.T, caminho string) *Estado {
	t.Helper()
	e, err := Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Fechar() })
	return e
}

func certo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func quer(t *testing.T, err, alvo error) {
	t.Helper()
	if !errors.Is(err, alvo) {
		t.Fatalf("veio %v; queria %v", err, alvo)
	}
}

func item(id, caminho string, pasta bool) modelo.Base {
	return modelo.Base{ID: id, Caminho: caminho, Pasta: pasta}
}

func conferirBase(t *testing.T, o operacoes, quer ...string) {
	t.Helper()
	itens, err := o.Base()
	certo(t, err)
	var veio []string
	for _, b := range itens {
		veio = append(veio, b.ID+"="+b.Caminho)
		var chave string
		certo(t, o.q.QueryRow("SELECT chave FROM base WHERE id = ?", b.ID).Scan(&chave))
		if chave != modelo.Chave(b.Caminho) {
			t.Errorf("chave %q não é a de %q", chave, b.Caminho)
		}
	}
	if !reflect.DeepEqual(veio, quer) {
		t.Errorf("base\nveio  %q\nqueria %q", veio, quer)
	}
}

func TestAbrirEReabrir(t *testing.T) {
	e, caminho := abrir(t)
	for pragma, quer := range map[string]string{"journal_mode": "wal", "synchronous": "2", "foreign_keys": "1", "busy_timeout": "10000"} {
		var v string
		certo(t, e.db.QueryRow("PRAGMA "+pragma).Scan(&v))
		if v != quer {
			t.Errorf("%s = %s", pragma, v)
		}
	}
	b := modelo.Base{ID: "1", Caminho: "Empresa/Ação.pdf", Etag: "abc", Tamanho: 1 << 40, Mtime: time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.Local)}
	antigo := modelo.Base{ID: "2", Caminho: "Empresa/b", Mtime: time.Unix(0, 0)}
	certo(t, errors.Join(e.GravarBase(b), e.GravarBase(antigo), e.GravarBase(item("3", "Empresa/c", true)), e.Fechar()))
	itens, err := reabrir(t, caminho).Base()
	certo(t, err)
	if len(itens) != 3 || !itens[0].Mtime.Equal(b.Mtime) || !itens[1].Mtime.Equal(antigo.Mtime) || !itens[2].Mtime.IsZero() || !itens[2].Pasta {
		t.Fatalf("veio %+v", itens)
	}
	itens[0].Mtime = b.Mtime
	if itens[0] != b {
		t.Errorf("veio %+v", itens[0])
	}
}

func TestArquivoQueNaoServe(t *testing.T) {
	dir := t.TempDir()
	lixo := filepath.Join(dir, "lixo.db")
	conteudo := []byte(strings.Repeat("isto não é um banco ", 500))
	certo(t, os.WriteFile(lixo, conteudo, 0o600))
	_, err := Abrir(lixo)
	quer(t, err, ErrCorrompido)
	if b, _ := os.ReadFile(lixo); string(b) != string(conteudo) {
		t.Error("mexeu no arquivo corrompido")
	}

	// Páginas estragadas no meio de um banco de verdade.
	e, caminho := abrir(t)
	certo(t, e.Transacao(func(tx Tx) error {
		for i := range 2000 {
			if err := tx.GravarBase(item(fmt.Sprint(i), fmt.Sprintf("E/%d", i), false)); err != nil {
				return err
			}
		}
		return nil
	}))
	certo(t, e.Fechar())
	b, err := os.ReadFile(caminho)
	certo(t, err)
	for i := len(b) / 2; i < len(b)/2+8192; i++ {
		b[i] = 0x5a
	}
	certo(t, os.WriteFile(caminho, b, 0o600))
	_, err = Abrir(caminho)
	quer(t, err, ErrCorrompido)

	for comando, alvo := range map[string]error{"PRAGMA user_version = 99": ErrVersaoNova, "CREATE TABLE outra (x)": ErrCorrompido} {
		p := filepath.Join(t.TempDir(), "x.db")
		db, err := sql.Open("sqlite", p)
		certo(t, err)
		_, err = db.Exec(comando)
		certo(t, errors.Join(err, db.Close()))
		_, err = Abrir(p)
		quer(t, err, alvo)
	}
}

func TestVincular(t *testing.T) {
	e, caminho := abrir(t)
	c := Conta{"https://n.ts.net", "ana@x.com", "/casa/Nuvem"}
	if e.Vincular(Conta{Usuario: "ana"}) == nil {
		t.Error("aceitou conta incompleta")
	}
	certo(t, errors.Join(e.Vincular(c), e.Vincular(c), e.Fechar()))
	e = reabrir(t, caminho)
	certo(t, e.Vincular(Conta{"https://N.ts.net", "Ana@x.com", "/casa/Nuvem/"}))
	for _, outra := range []Conta{{"https://m.ts.net", c.Usuario, c.Pasta}, {c.Servidor, "bia@x.com", c.Pasta}, {c.Servidor, c.Usuario, "/casa/Outra"}} {
		quer(t, e.Vincular(outra), ErrOutraConta)
	}
	certo(t, e.Vincular(c))
}

func TestBaseOcupada(t *testing.T) {
	e, _ := abrir(t)
	certo(t, errors.Join(e.GravarBase(item("1", "E/a", false)), e.GravarBase(item("2", "E/b", false))))
	quer(t, e.GravarBase(item("3", "e/A", false)), ErrCaminhoOcupado)
	quer(t, e.GravarBase(item("2", "E/A", false)), ErrCaminhoOcupado)
	quer(t, e.MoverBase("2", "E/a"), ErrCaminhoOcupado)
	quer(t, e.MoverBase("9", "E/z"), ErrNaoEncontrado)
	for _, ruim := range []modelo.Base{item("", "E/x", false), item("4", "E", true), item("4", "", false), item("4", "/x", false), item("4", "E/x/", true)} {
		if e.GravarBase(ruim) == nil {
			t.Errorf("aceitou %+v", ruim)
		}
	}
	conferirBase(t, e.operacoes, "1=E/a", "2=E/b")
	certo(t, errors.Join(e.EsquecerBase("1"), e.EsquecerBase("1"), e.GravarBase(item("2", "E/A", false))))
	conferirBase(t, e.operacoes, "2=E/A")
}

func TestMoverPastaDaBase(t *testing.T) {
	e, _ := abrir(t)
	for id, c := range map[string]string{"1": "E/a_%", "5": "E/aXY", "6": "E/a_%b", "7": "E/a_%0"} {
		certo(t, e.GravarBase(item(id, c, true)))
	}
	// Dentro, com a grafia da pasta diferente, e vizinhos que um LIKE pegaria.
	for id, c := range map[string]string{"2": "e/A_%/Ção", "3": "E/a_%/Ção/x", "8": "E/aXY/y", "9": "E/a_%b/z"} {
		certo(t, e.GravarBase(item(id, c, id == "2")))
	}
	certo(t, e.MoverBase("1", "Pessoal/Ünovo"))
	conferirBase(t, e.operacoes, "7=E/a_%0", "6=E/a_%b", "9=E/a_%b/z", "5=E/aXY", "8=E/aXY/y",
		"1=Pessoal/Ünovo", "2=Pessoal/Ünovo/Ção", "3=Pessoal/Ünovo/Ção/x")
	if e.MoverBase("1", "pessoal/ünovo/dentro") == nil {
		t.Error("moveu a pasta para dentro dela")
	}
	// Só as maiúsculas, e por GravarBase.
	certo(t, e.GravarBase(item("1", "Pessoal/ÜNOVO", true)))
	// Um filho encontra o lugar ocupado: nada se move, nem a pasta.
	certo(t, e.GravarBase(item("10", "E/livre/ção", false)))
	quer(t, e.MoverBase("1", "E/livre"), ErrCaminhoOcupado)
	conferirBase(t, e.operacoes, "7=E/a_%0", "6=E/a_%b", "9=E/a_%b/z", "5=E/aXY", "8=E/aXY/y", "10=E/livre/ção",
		"1=Pessoal/ÜNOVO", "2=Pessoal/ÜNOVO/Ção", "3=Pessoal/ÜNOVO/Ção/x")
}

func TestTransacao(t *testing.T) {
	e, caminho := abrir(t)
	if _, ok, err := e.Posicao(); ok || err != nil {
		t.Fatalf("base nova já tem posição (%v)", err)
	}
	certo(t, errors.Join(e.SubstituirEspacos([]Espaco{{"s", "Empresa", "compartilhado"}}), e.SubstituirArvore("s", nil), e.GravarPosicao(0)))
	parou := errors.New("parou")
	quer(t, e.Transacao(func(tx Tx) error {
		certo(t, errors.Join(tx.GravarRemoto(ItemRemoto{ID: "1", EspacoID: "s", Nome: "a"}), tx.GravarPosicao(7), tx.GravarBase(item("1", "E/a", false))))
		return parou
	}), parou)
	if p, ok, err := e.Posicao(); p != 0 || !ok || err != nil {
		t.Errorf("posição %d %v %v", p, ok, err)
	}
	conferirRemotos(t, e.operacoes)
	conferirBase(t, e.operacoes)

	// Uma operação que falha no meio da transação não deixa metade, mesmo que f siga em frente.
	certo(t, e.Transacao(func(tx Tx) error {
		certo(t, errors.Join(tx.GravarBase(item("1", "E/a", true)), tx.GravarBase(item("2", "E/a/x", false)), tx.GravarBase(item("3", "E/b/x", false))))
		quer(t, tx.MoverBase("1", "E/b"), ErrCaminhoOcupado)
		return errors.Join(tx.GravarRemoto(ItemRemoto{ID: "1", EspacoID: "s", Nome: "a"}), tx.GravarPosicao(7))
	}))
	certo(t, e.Fechar())
	e = reabrir(t, caminho)
	conferirBase(t, e.operacoes, "1=E/a", "2=E/a/x", "3=E/b/x")
	conferirRemotos(t, e.operacoes, "1=Empresa/a")
	if p, _, _ := e.Posicao(); p != 7 {
		t.Errorf("posição %d", p)
	}
}

func conferirRemotos(t *testing.T, o operacoes, quer ...string) {
	t.Helper()
	itens, err := o.Remotos()
	certo(t, err)
	var veio []string
	for _, r := range itens {
		veio = append(veio, r.ID+"="+r.Caminho)
	}
	if !reflect.DeepEqual(veio, quer) {
		t.Errorf("remotos\nveio  %q\nqueria %q", veio, quer)
	}
}

func r(id, espaco, pai, nome string, pasta bool) ItemRemoto {
	return ItemRemoto{ID: id, EspacoID: espaco, PaiID: pai, Nome: nome, Pasta: pasta}
}

func TestArvoreRemota(t *testing.T) {
	e, _ := abrir(t)
	quer(t, e.GravarRemoto(r("1", "s", "", "a", false)), ErrArvoreRemota) // espaço desconhecido
	certo(t, e.SubstituirEspacos([]Espaco{{"s", "Empresa", "compartilhado"}, {"p", "Pessoal", "pessoal"}}))
	mtime := time.Date(2026, 5, 6, 7, 8, 9, 10, time.UTC)
	// A ordem não importa: o filho pode vir antes do pai.
	certo(t, e.SubstituirArvore("s", []ItemRemoto{
		{ID: "3", EspacoID: "s", PaiID: "2", Nome: "x.pdf", Tamanho: 5, Etag: "h", Mtime: mtime},
		r("2", "s", "1", "Sub", true), r("1", "s", "", "Docs", true),
	}))
	certo(t, errors.Join(e.SubstituirArvore("p", nil), e.GravarRemoto(r("9", "p", "", "eu.txt", false))))
	conferirRemotos(t, e.operacoes, "1=Empresa/Docs", "2=Empresa/Docs/Sub", "3=Empresa/Docs/Sub/x.pdf", "9=Pessoal/eu.txt")
	itens, _ := e.Remotos()
	if x := itens[2]; x.Tamanho != 5 || x.Etag != "h" || !x.Mtime.Equal(mtime) || x.Pasta {
		t.Errorf("veio %+v", x)
	}

	// Renomear, mudar de espaço (com o conteúdo) e renomear o espaço são uma linha só.
	certo(t, e.GravarRemoto(r("1", "p", "", "Papéis", true)))
	certo(t, e.SubstituirEspacos([]Espaco{{"s", "Empresa", "compartilhado"}, {"p", "Meu", "pessoal"}}))
	conferirRemotos(t, e.operacoes, "1=Meu/Papéis", "2=Meu/Papéis/Sub", "3=Meu/Papéis/Sub/x.pdf", "9=Meu/eu.txt")
	certo(t, e.SubstituirArvore("s", nil)) // já não é dono de nada disso
	conferirRemotos(t, e.operacoes, "1=Meu/Papéis", "2=Meu/Papéis/Sub", "3=Meu/Papéis/Sub/x.pdf", "9=Meu/eu.txt")

	certo(t, errors.Join(e.RemoverRemoto(""), e.RemoverRemoto("1"), e.RemoverRemoto("1")))
	conferirRemotos(t, e.operacoes, "9=Meu/eu.txt")
	if e.SubstituirArvore("p", []ItemRemoto{r("7", "s", "", "a", false)}) == nil {
		t.Error("aceitou item de outro espaço")
	}
	conferirRemotos(t, e.operacoes, "9=Meu/eu.txt")
	certo(t, e.SubstituirEspacos([]Espaco{{"s", "Empresa", "compartilhado"}}))
	conferirRemotos(t, e.operacoes)
}

func TestArvoreRemotaInconsistente(t *testing.T) {
	casos := map[string][]ItemRemoto{
		"órfão":             {r("1", "s", "", "a", true), r("2", "s", "sumiu", "b", false)},
		"ciclo":             {r("1", "s", "2", "a", true), r("2", "s", "1", "b", true), r("3", "s", "1", "c", false)},
		"pai de si mesma":   {r("1", "s", "1", "a", true)},
		"pai é arquivo":     {r("1", "s", "", "a", false), r("2", "s", "1", "b", false)},
		"nome repetido":     {r("1", "s", "", "a", false), r("2", "s", "", "A", false)},
		"nome com barra":    {r("1", "s", "", "a/b", false)},
		"espaços homônimos": {r("1", "s", "", "a", false), r("2", "q", "", "b", false)},
	}
	for nome, itens := range casos {
		t.Run(nome, func(t *testing.T) {
			e, _ := abrir(t)
			certo(t, e.SubstituirEspacos([]Espaco{{"s", "Empresa", ""}, {"q", "EMPRESA", ""}}))
			// Por SubstituirArvore, para que o erro não seja só o de faltar listar.
			porEspaco := map[string][]ItemRemoto{}
			for _, i := range itens {
				porEspaco[i.EspacoID] = append(porEspaco[i.EspacoID], i)
			}
			certo(t, errors.Join(e.SubstituirArvore("s", porEspaco["s"]), e.SubstituirArvore("q", porEspaco["q"])))
			veio, err := e.Remotos()
			quer(t, err, ErrArvoreRemota)
			if veio != nil {
				t.Error("devolveu parte da árvore")
			}
			// Nem remover trava, e refazer a listagem resolve.
			certo(t, errors.Join(e.RemoverRemoto("1"), e.SubstituirArvore("q", nil),
				e.SubstituirArvore("s", []ItemRemoto{r("1", "s", "", "novo", false)})))
			conferirRemotos(t, e.operacoes, "1=Empresa/novo")
		})
	}
}

func TestEnvios(t *testing.T) {
	e, caminho := abrir(t)
	quero := Envio{Caminho: "Empresa/Vídeo.mp4", Endereco: "/api/v1/uploads/1", Hash: "h", Tamanho: 9, Mtime: time.Now(), Esperada: "velha"}
	antigo := quero
	antigo.Endereco = "/api/v1/uploads/0"
	certo(t, errors.Join(e.GravarEnvio(antigo), e.GravarEnvio(quero), e.Fechar()))
	e = reabrir(t, caminho)
	veio, ok, err := e.Envio("empresa/VÍDEO.mp4")
	certo(t, err)
	if !ok || !veio.Mtime.Equal(quero.Mtime) {
		t.Fatalf("veio %+v, %v", veio, ok)
	}
	veio.Mtime = quero.Mtime
	if veio != quero {
		t.Errorf("veio %+v", veio)
	}
	certo(t, errors.Join(e.ApagarEnvio(quero.Caminho), e.ApagarEnvio(quero.Caminho)))
	if _, ok, err := e.Envio(quero.Caminho); ok || err != nil {
		t.Errorf("ficou: %v %v", ok, err)
	}
}

func TestVolume(t *testing.T) {
	e, caminho := abrir(t)
	const total = itensDoVolume
	medir := func(nome string, limite time.Duration, f func() error) {
		t.Helper()
		inicio := time.Now()
		certo(t, f())
		d := time.Since(inicio)
		t.Logf("%s: %v", nome, d)
		if d > limite {
			t.Errorf("%s demorou demais", nome)
		}
	}
	itens := []ItemRemoto{r("raiz", "s", "", "Pasta", true)}
	for i := range total {
		itens = append(itens, r(fmt.Sprintf("id-%d", i), "s", "raiz", fmt.Sprintf("arquivo %d.pdf", i), false))
	}
	medir("gravar", time.Minute, func() error {
		return e.Transacao(func(tx Tx) error {
			if err := tx.SubstituirEspacos([]Espaco{{"s", "Empresa", ""}}); err != nil {
				return err
			}
			if err := tx.SubstituirArvore("s", itens); err != nil {
				return err
			}
			for _, i := range itens[1:] {
				if err := tx.GravarBase(modelo.Base{ID: i.ID, Caminho: "Empresa/Pasta/" + i.Nome, Etag: "h", Mtime: time.Now()}); err != nil {
					return err
				}
			}
			return tx.GravarBase(item("raiz", "Empresa/Pasta", true))
		})
	})
	medir("mover a pasta", 20*time.Second, func() error { return e.MoverBase("raiz", "Empresa/Outra") })
	medir("ler", 20*time.Second, func() error {
		b, err := e.Base()
		if err != nil {
			return err
		}
		n, err := e.Remotos()
		if len(b) != total+1 || len(n) != total+1 || b[1].Caminho != "Empresa/Outra/arquivo 0.pdf" {
			t.Errorf("vieram %d e %d", len(b), len(n))
		}
		return err
	})
	certo(t, e.Fechar())
	medir("abrir", 20*time.Second, func() error { reabrir(t, caminho); return nil })
}

func TestVariasGoroutines(t *testing.T) {
	e, _ := abrir(t)
	erros := make(chan error, 8)
	for g := range 8 {
		go func() {
			var err error
			for i := range 20 {
				id := fmt.Sprintf("%d-%d", g, i)
				_, lendo := e.Base()
				err = errors.Join(err, lendo, e.Transacao(func(tx Tx) error { return tx.GravarBase(item(id, "E/"+id, false)) }))
			}
			erros <- err
		}()
	}
	for range 8 {
		certo(t, <-erros)
	}
	if b, _ := e.Base(); len(b) != 160 {
		t.Errorf("vieram %d", len(b))
	}
}
