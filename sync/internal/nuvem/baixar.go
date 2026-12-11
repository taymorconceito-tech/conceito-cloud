package nuvem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// ErrMudou indica que o arquivo foi trocado na nuvem durante a operação: comece de novo.
var ErrMudou = errors.New("o arquivo mudou na nuvem durante a transferência")

type Baixado struct {
	Etag    string
	Tamanho int64
	Mtime   time.Time
}

// Baixar grava o conteúdo em destino, que deve estar vazio, e confere o hash com a ETag. Se a
// conexão cair, continua do ponto em que parou. Em caso de erro, o que ficou em destino não serve.
func (c *Cliente) Baixar(ctx context.Context, id string, destino *os.File) (Baixado, error) {
	var b Baixado
	resumo := sha256.New()
	saida := io.MultiWriter(destino, resumo)

	err := c.tentar(ctx, 5, func() (bool, error) {
		r, err := c.requisicao(ctx, "GET", "/api/v1/itens/"+url.PathEscape(id)+"/conteudo", nil)
		if err != nil {
			return false, err
		}
		esperado := 200
		if b.Tamanho > 0 {
			esperado = 206
			r.Header.Set("Range", fmt.Sprintf("bytes=%d-", b.Tamanho))
			r.Header.Set("If-Range", `"`+b.Etag+`"`)
		}
		res, err := c.fazer(r, 200, 206)
		if err != nil {
			// Caiu depois do último byte: não há mais trecho a pedir, e o hash decide.
			if b.Tamanho > 0 && TemStatus(err, 416) {
				return false, nil
			}
			return false, err
		}
		defer res.Body.Close()
		etag := strings.Trim(res.Header.Get("ETag"), `"`)
		if len(etag) != 64 {
			return false, fmt.Errorf("%w: resposta sem ETag", ErrSemConexao)
		}
		if b.Tamanho > 0 && (res.StatusCode != esperado || etag != b.Etag) {
			return false, ErrMudou
		}
		b.Etag = etag
		b.Mtime, _ = time.Parse(time.RFC1123, res.Header.Get("Last-Modified"))
		leitura := &leitor{r: res.Body}
		n, err := io.Copy(saida, leitura)
		b.Tamanho += n
		if e := leitura.falha(); e != nil {
			return n > 0, semConexao(ctx, e)
		}
		return n > 0, err // falha ao gravar no disco não melhora com outra tentativa
	})
	if err != nil {
		return b, err
	}
	if hex.EncodeToString(resumo.Sum(nil)) != b.Etag {
		return b, fmt.Errorf("%w: o conteúdo não confere com a ETag", ErrMudou)
	}
	return b, nil
}

// leitor lembra a falha de quem está sendo lido, para separá-la da falha do outro lado: num
// download, rede e disco; num envio, disco e rede. O http pode ler em outra goroutine.
type leitor struct {
	r   io.Reader
	err atomic.Pointer[error]
}

func (l *leitor) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if err != nil && err != io.EOF {
		l.err.Store(&err)
	}
	return n, err
}

func (l *leitor) falha() error {
	if e := l.err.Load(); e != nil {
		return *e
	}
	return nil
}
