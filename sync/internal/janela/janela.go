// Package janela é a interface visual do programa: uma página própria, servida só para este
// computador e mostrada numa janela sem barras do navegador que já vem no Windows.
package janela

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed pagina
var arquivos embed.FS

type Tela string

const (
	Instalar Tela = "instalar"
	Entrar   Tela = "entrar"
	Painel   Tela = "painel"
	Remover  Tela = "remover"
	// Fim mostra só Mensagem.
	Fim Tela = "fim"
)

// Estado é tudo o que a janela mostra. Nenhuma senha passa por aqui.
type Estado struct {
	Tela     Tela   `json:"tela"`
	Versao   string `json:"versao"`
	Mensagem string `json:"mensagem"`
	// Instalada é a versão que já está no computador; vazia na primeira instalação.
	Instalada string `json:"instalada"`

	Servidor string `json:"servidor"`
	Usuario  string `json:"usuario"`
	Pasta    string `json:"pasta"`
	// SSH é o servidor do túnel; vazio quando o acesso é direto, pelo Servidor.
	SSH string `json:"ssh"`
	// Comando é o que falta rodar no servidor para ele aceitar este computador.
	Comando string `json:"comando"`

	// Só no Painel.
	Figura    string  `json:"figura"`
	Titulo    string  `json:"titulo"`
	Detalhe   string  `json:"detalhe"`
	Pausado   bool    `json:"pausado"`
	Exclusoes int     `json:"exclusoes"`
	Pedido    string  `json:"pedido"` // identifica as exclusões que estão na tela
	Avisos    []Aviso `json:"avisos"`
	Inicio    bool    `json:"inicio"` // abre com o Windows
	TemInicio bool    `json:"temInicio"`
}

type Aviso struct {
	Caminho string `json:"caminho"`
	Motivo  string `json:"motivo"`
}

// Pedido é o que a pessoa fez na janela.
type Pedido struct {
	Acao     string `json:"acao"`
	Servidor string `json:"servidor"`
	SSH      string `json:"ssh"`
	Pasta    string `json:"pasta"`
	Pedido   string `json:"pedido"`
	Ligar    bool   `json:"ligar"`
}

const (
	intervalo = 300 * time.Millisecond
	// semJanela é quanto esperar sem nenhuma janela ligada antes de dar por fechada: recarregar a
	// página ou acordar o computador derruba a ligação por um instante.
	semJanela = 4 * time.Second
	// prazoParaAbrir cobre a primeira abertura do navegador num computador lento.
	prazoParaAbrir = 90 * time.Second
	// tentarDeNovo: um navegador que está fechando pode engolir o pedido de abrir outra janela.
	tentarDeNovo = 8 * time.Second
)

type Janela struct {
	estado func() Estado
	agir   func(context.Context, Pedido) error
	abrir  func(endereco string) error

	ctx      context.Context
	parar    context.CancelFunc
	senha    string
	maquina  string
	servidor *http.Server
	fechada  chan struct{}

	trava   sync.Mutex
	atual   int // número da ligação mais nova; as anteriores fecham
	ligadas int
	relogio *time.Timer
}

// Nova prepara a janela, sem mostrá-la. estado é chamada o tempo todo e precisa ser rápida. agir
// pode demorar: a página espera e mostra o erro, se houver.
//
// perfil separa o navegador de cada tipo de janela: a do instalador se fecha enquanto a do programa
// abre, e no mesmo navegador a segunda poderia se perder.
func Nova(perfil string, estado func() Estado, agir func(context.Context, Pedido) error) (*Janela, error) {
	return nova(estado, agir, func(endereco string) error { return abrirNavegador(endereco, perfil) })
}

func nova(estado func() Estado, agir func(context.Context, Pedido) error, abrir func(string) error) (*Janela, error) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ctx, parar := context.WithCancel(context.Background())
	j := &Janela{estado: estado, agir: agir, abrir: abrir, ctx: ctx, parar: parar,
		senha: rand.Text(), maquina: ouvinte.Addr().String(), fechada: make(chan struct{}, 1)}
	pagina, _ := fs.Sub(arquivos, "pagina")
	rotas := http.NewServeMux()
	rotas.Handle("GET /", http.FileServerFS(pagina))
	rotas.HandleFunc("GET /estado", j.enviarEstado)
	rotas.HandleFunc("POST /acao", j.receberAcao)
	j.servidor = &http.Server{Handler: j.proteger(rotas), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = j.servidor.Serve(ouvinte) }()
	return j, nil
}

// Mostrar abre a janela. Se já houver uma, a nova toma o lugar dela.
func (j *Janela) Mostrar() error {
	j.trava.Lock()
	if j.ligadas == 0 {
		j.esperarJanela(prazoParaAbrir)
	}
	j.trava.Unlock()
	// Depois do #, a senha não vai em nenhuma requisição da página.
	endereco := "http://" + j.maquina + "/#" + j.senha
	if err := j.abrir(endereco); err != nil {
		return err
	}
	j.trava.Lock()
	defer j.trava.Unlock()
	antes := j.atual
	time.AfterFunc(tentarDeNovo, func() {
		j.trava.Lock()
		chegou := j.atual != antes || j.ligadas > 0
		j.trava.Unlock()
		// Se as duas aparecerem, a mais nova fica e a outra se fecha.
		if !chegou && j.ctx.Err() == nil {
			_ = j.abrir(endereco)
		}
	})
	return nil
}

// Fechada avisa quando a pessoa fecha a janela, ou quando ela não chegou a abrir.
func (j *Janela) Fechada() <-chan struct{} { return j.fechada }

// Encerrar fecha a janela e o servidor.
func (j *Janela) Encerrar() {
	j.parar()
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelar()
	_ = j.servidor.Shutdown(ctx)
	_ = j.servidor.Close()
}

// proteger impede que outra página aberta no navegador, ou outro nome apontado para 127.0.0.1,
// converse com o programa.
func (j *Janela) proteger(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origem := r.Header.Get("Origin")
		if r.Host != j.maquina || origem != "" && origem != "http://"+j.maquina {
			http.Error(w, "recusado", http.StatusForbidden)
			return
		}
		c := w.Header()
		c.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "no-referrer")
		c.Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func (j *Janela) autorizado(w http.ResponseWriter, senha string) bool {
	if subtle.ConstantTimeCompare([]byte(senha), []byte(j.senha)) == 1 {
		return true
	}
	http.Error(w, "recusado", http.StatusForbidden)
	return false
}

// enviarEstado manda o estado a cada mudança. Enquanto esta ligação existir, a janela está aberta.
func (j *Janela) enviarEstado(w http.ResponseWriter, r *http.Request) {
	if !j.autorizado(w, r.URL.Query().Get("senha")) {
		return
	}
	minha := j.ligar()
	defer j.desligar()
	w.Header().Set("Content-Type", "text/event-stream")
	saida := http.NewResponseController(w)
	enviar := func(evento, dados string) bool {
		_, err := w.Write([]byte("event: " + evento + "\ndata: " + dados + "\n\n"))
		return err == nil && saida.Flush() == nil
	}
	ritmo := time.NewTicker(intervalo)
	defer ritmo.Stop()
	for anterior := ""; ; {
		b, err := json.Marshal(j.estado())
		if err != nil {
			return
		}
		if s := string(b); s != anterior {
			if anterior = s; !enviar("estado", s) {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-j.ctx.Done():
			enviar("fechar", "{}")
			return
		case <-ritmo.C:
		}
		j.trava.Lock()
		substituida := minha != j.atual
		j.trava.Unlock()
		if substituida {
			enviar("fechar", "{}")
			return
		}
	}
}

func (j *Janela) ligar() int {
	j.trava.Lock()
	defer j.trava.Unlock()
	if j.relogio != nil {
		j.relogio.Stop()
	}
	j.atual++
	j.ligadas++
	return j.atual
}

func (j *Janela) desligar() {
	j.trava.Lock()
	defer j.trava.Unlock()
	if j.ligadas--; j.ligadas == 0 {
		j.esperarJanela(semJanela)
	}
}

// esperarJanela é chamada com a trava.
func (j *Janela) esperarJanela(prazo time.Duration) {
	if j.relogio != nil {
		j.relogio.Stop()
	}
	j.relogio = time.AfterFunc(prazo, func() {
		j.trava.Lock()
		defer j.trava.Unlock()
		if j.ligadas > 0 {
			return
		}
		select {
		case j.fechada <- struct{}{}:
		default:
		}
	})
}

func (j *Janela) receberAcao(w http.ResponseWriter, r *http.Request) {
	if !j.autorizado(w, r.Header.Get("X-Senha")) {
		return
	}
	var p Pedido
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&p); err != nil {
		http.Error(w, "pedido ilegível", http.StatusBadRequest)
		return
	}
	// Com o contexto da janela, e não o da requisição: fechar a página no meio de uma instalação
	// não pode deixá-la pela metade.
	resposta := map[string]string{}
	if err := j.agir(j.ctx, p); errors.Is(err, context.Canceled) {
		resposta["erro"] = "Cancelado"
	} else if err != nil {
		resposta["erro"] = err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resposta)
}
