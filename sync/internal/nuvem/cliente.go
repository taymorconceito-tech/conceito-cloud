// Package nuvem fala com a API da Conceito Cloud (ADR 0005).
package nuvem

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Versao vai no User-Agent. É preenchida na compilação.
var Versao = "dev"

const prazoCurto = 60 * time.Second

// Erro é uma recusa da API: o servidor respondeu, e a resposta é esta.
type Erro struct {
	Status   int             `json:"-"`
	Codigo   string          `json:"code"`
	Mensagem string          `json:"message"`
	Detalhes json.RawMessage `json:"details"`
}

func (e *Erro) Error() string { return fmt.Sprintf("%s (%d %s)", e.Mensagem, e.Status, e.Codigo) }

// ErrSemConexao marca toda falha em que não dá para saber o que o servidor tem. Quem sincroniza
// espera e tenta de novo; nunca conclui que um arquivo deixou de existir (ADR 0006).
var ErrSemConexao = errors.New("sem conexão com a nuvem")

// TemStatus diz se o erro é uma recusa da API com algum destes status.
func TemStatus(err error, status ...int) bool {
	var e *Erro
	if !errors.As(err, &e) {
		return false
	}
	for _, s := range status {
		if e.Status == s {
			return true
		}
	}
	return false
}

type Cliente struct {
	servidor       string
	usuario, senha string
	http           *http.Client
	// pedaco é o tamanho de cada PATCH do envio.
	pedaco int64
	// barreira, se houver, diz por que ainda não dá para falar com a nuvem.
	barreira func() error
	// espera é a pausa antes da nova tentativa n (a partir de 1).
	espera func(n int) time.Duration
}

// Novo não faz nenhuma requisição. O servidor vem de config.NormalizarServidor.
func Novo(servidor, usuario, senha string) *Cliente {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 15 * time.Second}).DialContext
	t.MaxIdleConnsPerHost = 8
	// Um arquivo já comprimido por gzip não pode chegar descomprimido.
	t.DisableCompression = true
	return &Cliente{
		servidor: servidor,
		usuario:  usuario,
		senha:    senha,
		http: &http.Client{
			Transport: t,
			// A API nunca redireciona. Seguir um redirecionamento mandaria a senha a outro lugar.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		pedaco: 50 << 20,
		espera: func(n int) time.Duration { return min(time.Second<<(n-1), 30*time.Second) },
	}
}

// Bloqueio é uma falta de conexão com motivo conhecido.
type Bloqueio struct{ Motivo error }

func (b *Bloqueio) Error() string { return b.Motivo.Error() }

// SoQuando faz toda chamada falhar, sem sair deste computador, enquanto barreira devolver um erro.
func (c *Cliente) SoQuando(barreira func() error) { c.barreira = barreira }

func (c *Cliente) requisicao(ctx context.Context, metodo, caminho string, corpo io.Reader) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, metodo, c.servidor+caminho, corpo)
	if err != nil {
		return nil, err
	}
	if c.usuario != "" {
		r.SetBasicAuth(c.usuario, c.senha)
	}
	r.Header.Set("X-Conceito-CSRF", "1")
	r.Header.Set("User-Agent", "conceito-sync/"+Versao)
	return r, nil
}

// fazer devolve a resposta só se o status for um dos esperados. Quem chama fecha o corpo.
func (c *Cliente) fazer(r *http.Request, esperados ...int) (*http.Response, error) {
	if c.barreira != nil {
		if err := c.barreira(); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSemConexao, &Bloqueio{err})
		}
	}
	res, err := c.http.Do(r)
	if err != nil {
		return nil, semConexao(r.Context(), err)
	}
	for _, s := range esperados {
		if res.StatusCode == s {
			return res, nil
		}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	return nil, traduzir(res.StatusCode, b)
}

func traduzir(status int, corpo []byte) error {
	e := &Erro{Status: status}
	ehNosso := json.Unmarshal(corpo, e) == nil && e.Codigo != ""
	if !ehNosso {
		e.Codigo, e.Mensagem = "http_"+strconv.Itoa(status), http.StatusText(status)
	}
	// 5xx sem o nosso formato vem do nginx ou do Tailscale: a API nem foi ouvida.
	if status == 502 || status == 503 || status == 504 {
		return fmt.Errorf("%w: %w", ErrSemConexao, e)
	}
	return e
}

func semConexao(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %w", ErrSemConexao, err)
}

// json faz uma chamada curta. saida nula ignora o corpo.
func (c *Cliente) json(ctx context.Context, metodo, caminho string, entrada, saida any) error {
	ctx, cancelar := context.WithTimeout(ctx, prazoCurto)
	defer cancelar()
	var corpo io.Reader
	if entrada != nil {
		b, err := json.Marshal(entrada)
		if err != nil {
			return err
		}
		corpo = bytes.NewReader(b)
	}
	r, err := c.requisicao(ctx, metodo, "/api/v1"+caminho, corpo)
	if err != nil {
		return err
	}
	if entrada != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := c.fazer(r, 200, 201, 204)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if saida == nil {
		return nil
	}
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return semConexao(ctx, err)
	}
	if err := json.Unmarshal(b, saida); err != nil {
		// Um 200 que não é a API (página de login de uma rede wi-fi, por exemplo).
		return fmt.Errorf("%w: resposta inesperada: %w", ErrSemConexao, err)
	}
	return nil
}

type Usuario struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Nome  string `json:"nome"`
}

// Quem confere a senha e diz de quem ela é.
func (c *Cliente) Quem(ctx context.Context) (Usuario, error) {
	var u Usuario
	err := c.json(ctx, "GET", "/auth/session", nil, &u)
	if err == nil && u.ID == "" {
		err = fmt.Errorf("%w: resposta inesperada", ErrSemConexao)
	}
	return u, err
}

type Espaco struct {
	ID   string `json:"id"`
	Tipo string `json:"tipo"`
	Nome string `json:"nome"`
}

func (c *Cliente) Espacos(ctx context.Context) ([]Espaco, error) {
	var e []Espaco
	return e, c.json(ctx, "GET", "/espacos", nil, &e)
}

type Item struct {
	ID string `json:"id"`
	// PastaID é vazio na raiz do espaço.
	PastaID string    `json:"pastaId"`
	Nome    string    `json:"nome"`
	Tipo    string    `json:"tipo"`
	Tamanho int64     `json:"tamanho"`
	Etag    string    `json:"etag"`
	Mtime   time.Time `json:"mtime"`
}

func (i Item) EhPasta() bool { return i.Tipo == "pasta" }

// Local é uma pasta da nuvem; PastaID vazio é a raiz do espaço.
type Local struct {
	EspacoID string
	PastaID  string
}

func (l Local) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"espacoId": l.EspacoID, "pastaId": nuloSeVazio(l.PastaID)})
}

func nuloSeVazio(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Listar devolve a pasta inteira ou um erro. Nunca uma parte: o que faltasse pareceria excluído.
func (c *Cliente) Listar(ctx context.Context, l Local) ([]Item, error) {
	itens := []Item{}
	q := url.Values{"limite": {"500"}}
	if l.PastaID != "" {
		q.Set("pasta", l.PastaID)
	}
	for {
		var p struct {
			Itens   []Item `json:"itens"`
			Proximo string `json:"proximo"`
		}
		caminho := "/espacos/" + url.PathEscape(l.EspacoID) + "/itens?" + q.Encode()
		if err := c.json(ctx, "GET", caminho, nil, &p); err != nil {
			return nil, err
		}
		if p.Itens == nil {
			return nil, fmt.Errorf("%w: resposta inesperada", ErrSemConexao)
		}
		itens = append(itens, p.Itens...)
		if p.Proximo == "" {
			return itens, nil
		}
		q.Set("cursor", p.Proximo)
	}
}

func (c *Cliente) Item(ctx context.Context, id string) (Item, error) {
	var i Item
	return i, c.json(ctx, "GET", "/itens/"+url.PathEscape(id), nil, &i)
}

func (c *Cliente) CriarPasta(ctx context.Context, l Local, nome string) (Item, error) {
	var i Item
	corpo := map[string]any{"nome": nome, "pastaId": nuloSeVazio(l.PastaID)}
	return i, c.json(ctx, "POST", "/espacos/"+url.PathEscape(l.EspacoID)+"/pastas", corpo, &i)
}

// Mover renomeia e muda de pasta de uma vez. Os dois sempre vão: repetir não muda o resultado.
func (c *Cliente) Mover(ctx context.Context, id string, l Local, nome string) (Item, error) {
	var i Item
	corpo := map[string]any{"nome": nome, "local": l}
	return i, c.json(ctx, "PATCH", "/itens/"+url.PathEscape(id), corpo, &i)
}

// Excluir manda para a lixeira. Com etag, o servidor recusa (412) se o conteúdo já for outro.
func (c *Cliente) Excluir(ctx context.Context, id, etag string) error {
	caminho := "/itens/" + url.PathEscape(id)
	if etag != "" {
		caminho += "?" + url.Values{"etag": {etag}}.Encode()
	}
	return c.json(ctx, "DELETE", caminho, nil, nil)
}

type Mudanca struct {
	Seq      int64  `json:"seq"`
	EspacoID string `json:"espacoId"`
	ItemID   string `json:"itemId"`
	Tipo     string `json:"tipo"`
	Caminho  string `json:"caminho"`
	Etag     string `json:"etag"`
}

// PosicaoAtual deve ser lida antes de listar a árvore: o que mudar durante a listagem volta
// depois em Mudancas, em vez de se perder. A geração muda quando a nuvem é restaurada de um backup:
// aí nada do que se sabia dela vale.
func (c *Cliente) PosicaoAtual(ctx context.Context) (posicao int64, geracao string, err error) {
	p, err := c.mudancas(ctx, "")
	return p.Posicao, p.Geracao, err
}

// Mudancas devolve tudo depois de `desde`, em ordem, e a nova posição. Só vale para a geração dada.
func (c *Cliente) Mudancas(ctx context.Context, desde int64, geracao string) ([]Mudanca, int64, error) {
	todas := []Mudanca{}
	for {
		p, err := c.mudancas(ctx, "?limite=1000&since="+strconv.FormatInt(desde, 10))
		if err != nil {
			return nil, 0, err
		}
		if p.Geracao != geracao {
			return nil, 0, fmt.Errorf("%w: a nuvem foi restaurada agora", ErrSemConexao)
		}
		todas = append(todas, p.Mudancas...)
		desde = p.Posicao
		if !p.TemMais {
			return todas, desde, nil
		}
	}
}

type paginaDeMudancas struct {
	Mudancas []Mudanca `json:"mudancas"`
	Posicao  int64     `json:"posicao"`
	TemMais  bool      `json:"temMais"`
	Geracao  string    `json:"geracao"`
}

func (c *Cliente) mudancas(ctx context.Context, consulta string) (paginaDeMudancas, error) {
	var p paginaDeMudancas
	err := c.json(ctx, "GET", "/changes"+consulta, nil, &p)
	if err == nil && (p.Mudancas == nil || p.Geracao == "") {
		err = fmt.Errorf("%w: resposta inesperada", ErrSemConexao)
	}
	return p, err
}

// tentar repete enquanto faltar conexão, com pausas crescentes, até `vezes`.
func (c *Cliente) tentar(ctx context.Context, vezes int, fn func() (avancou bool, err error)) error {
	for n := 1; ; n++ {
		avancou, err := fn()
		if err == nil || !errors.Is(err, ErrSemConexao) {
			return err
		}
		if avancou {
			n = 1
		}
		if n >= vezes {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.espera(n)):
		}
	}
}
