package nuvem

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const rotaEnvios = "/api/v1/uploads"

type Envio struct {
	Destino Local
	Nome    string
	Tamanho int64
	Mtime   time.Time
	// Esperada é a ETag que deve estar lá agora: a recusa (412) protege uma edição que ainda não
	// vimos. Vazia significa "não deve existir nada com esse nome".
	Esperada string
	// Endereco de um envio interrompido, para continuar. AoCriar recebe o de um envio novo.
	Endereco string
	AoCriar  func(endereco string)
}

type Enviado struct {
	ItemID string
	// Etag é o hash do que o servidor recebeu. Se não for o hash do arquivo local, ele mudou
	// durante o envio.
	Etag   string
	Criado bool
}

// errRecomecar: o servidor não tem mais este envio.
var errRecomecar = errors.New("envio desconhecido")

// Enviar manda o conteúdo em pedaços (tus), retomando depois de quedas. Só substitui o arquivo
// na nuvem quando tudo chegou.
func (c *Cliente) Enviar(ctx context.Context, conteudo io.ReaderAt, e Envio) (Enviado, error) {
	for recomecos := 0; ; recomecos++ {
		r, err := c.enviar(ctx, conteudo, e)
		if errors.Is(err, errRecomecar) && recomecos < 2 {
			e.Endereco = ""
			continue
		}
		return r, err
	}
}

func (c *Cliente) enviar(ctx context.Context, conteudo io.ReaderAt, e Envio) (Enviado, error) {
	var feito *Enviado
	posicao := int64(-1) // desconhecida: pergunta ao servidor
	if e.Endereco == "" {
		err := c.tentar(ctx, 5, func() (bool, error) {
			endereco, pronto, err := c.criarEnvio(ctx, e)
			e.Endereco, feito = endereco, pronto
			return false, err
		})
		if err != nil {
			return Enviado{}, err
		}
		if feito != nil {
			return *feito, nil
		}
		if e.AoCriar != nil {
			e.AoCriar(e.Endereco)
		}
		posicao = 0
	}

	err := c.tentar(ctx, 8, func() (bool, error) {
		if posicao < 0 {
			p, pronto, err := c.consultarEnvio(ctx, e)
			if err != nil {
				return false, err
			}
			if pronto != nil {
				feito = pronto
				return true, nil
			}
			posicao = p
		}
		avancou := false
		for feito == nil {
			nova, pronto, err := c.mandarPedaco(ctx, conteudo, e, posicao)
			if err != nil {
				posicao = -1
				return avancou, err
			}
			avancou = true
			posicao, feito = nova, pronto
		}
		return true, nil
	})
	if err != nil {
		return Enviado{}, err
	}
	return *feito, nil
}

func (c *Cliente) criarEnvio(ctx context.Context, e Envio) (string, *Enviado, error) {
	ctx, cancelar := context.WithTimeout(ctx, prazoCurto)
	defer cancelar()
	r, err := c.requisicao(ctx, "POST", rotaEnvios, nil)
	if err != nil {
		return "", nil, err
	}
	campos := [][2]string{
		{"espacoId", e.Destino.EspacoID},
		{"nome", e.Nome},
		{"mtime", strconv.FormatInt(max(e.Mtime.UnixMilli(), 0), 10)},
		{"etag", e.Esperada},
	}
	if e.Destino.PastaID != "" {
		campos = append(campos, [2]string{"pastaId", e.Destino.PastaID})
	}
	partes := make([]string, len(campos))
	for i, kv := range campos {
		partes[i] = strings.TrimSpace(kv[0] + " " + base64.StdEncoding.EncodeToString([]byte(kv[1])))
	}
	r.Header.Set("Tus-Resumable", "1.0.0")
	r.Header.Set("Upload-Length", strconv.FormatInt(e.Tamanho, 10))
	r.Header.Set("Upload-Metadata", strings.Join(partes, ","))
	res, err := c.fazer(r, 201)
	if err != nil {
		return "", nil, err
	}
	res.Body.Close()
	// Arquivo vazio: termina na criação.
	if feito := lerResultado(res.Header); feito != nil {
		return "", feito, nil
	}
	// Só o caminho: a senha nunca vai para outro servidor que o cabeçalho indicasse.
	u, err := url.Parse(res.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(u.Path, rotaEnvios+"/") {
		return "", nil, fmt.Errorf("%w: resposta sem o endereço do envio", ErrSemConexao)
	}
	return u.Path, nil, nil
}

func (c *Cliente) consultarEnvio(ctx context.Context, e Envio) (int64, *Enviado, error) {
	ctx, cancelar := context.WithTimeout(ctx, prazoCurto)
	defer cancelar()
	if !strings.HasPrefix(e.Endereco, rotaEnvios+"/") {
		return 0, nil, errRecomecar
	}
	r, err := c.requisicao(ctx, "HEAD", e.Endereco, nil)
	if err != nil {
		return 0, nil, err
	}
	r.Header.Set("Tus-Resumable", "1.0.0")
	res, err := c.fazer(r, 200, 204)
	if err != nil {
		return 0, nil, interpretar(err)
	}
	res.Body.Close()
	if feito := lerResultado(res.Header); feito != nil {
		return 0, feito, nil
	}
	posicao, err := strconv.ParseInt(res.Header.Get("Upload-Offset"), 10, 64)
	// Outro tamanho: o arquivo local mudou desde que este envio começou.
	if err != nil || res.Header.Get("Upload-Length") != strconv.FormatInt(e.Tamanho, 10) ||
		posicao < 0 || posicao >= e.Tamanho {
		return 0, nil, errRecomecar
	}
	return posicao, nil, nil
}

func (c *Cliente) mandarPedaco(ctx context.Context, conteudo io.ReaderAt, e Envio, posicao int64) (int64, *Enviado, error) {
	n := min(c.pedaco, e.Tamanho-posicao)
	corpo := &leitor{r: io.NewSectionReader(conteudo, posicao, n)}
	r, err := c.requisicao(ctx, "PATCH", e.Endereco, corpo)
	if err != nil {
		return 0, nil, err
	}
	r.ContentLength = n
	r.Header.Set("Tus-Resumable", "1.0.0")
	r.Header.Set("Upload-Offset", strconv.FormatInt(posicao, 10))
	r.Header.Set("Content-Type", "application/offset+octet-stream")
	res, err := c.fazer(r, 204, 200)
	if e := corpo.falha(); e != nil {
		if err == nil {
			res.Body.Close()
		}
		return 0, nil, fmt.Errorf("não consegui ler o arquivo: %w", e)
	}
	if err != nil {
		return 0, nil, interpretar(err)
	}
	res.Body.Close()
	if feito := lerResultado(res.Header); feito != nil {
		return 0, feito, nil
	}
	nova, err := strconv.ParseInt(res.Header.Get("Upload-Offset"), 10, 64)
	if err != nil || nova <= posicao || nova >= e.Tamanho {
		return 0, nil, fmt.Errorf("%w: resposta inesperada ao envio", ErrSemConexao)
	}
	return nova, nil, nil
}

// interpretar separa o que se resolve esperando do que exige começar de novo.
func interpretar(err error) error {
	switch {
	case TemStatus(err, http.StatusNotFound, http.StatusGone):
		return errRecomecar
	// 423: o servidor ainda está finalizando, ou a conexão caída ainda segura o envio.
	// 409 sem o nosso código: a posição não bate; a próxima volta pergunta qual é.
	case TemStatus(err, http.StatusLocked), codigo(err) == "http_409":
		return fmt.Errorf("%w: %w", ErrSemConexao, err)
	}
	return err
}

func codigo(err error) string {
	var e *Erro
	if errors.As(err, &e) {
		return e.Codigo
	}
	return ""
}

func lerResultado(h http.Header) *Enviado {
	if h.Get("X-Conceito-Item") == "" {
		return nil
	}
	return &Enviado{
		ItemID: h.Get("X-Conceito-Item"),
		Etag:   h.Get("X-Conceito-Etag"),
		Criado: h.Get("X-Conceito-Criado") == "1",
	}
}
