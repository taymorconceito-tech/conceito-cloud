// Package sobdemanda faz arquivos aparecerem na pasta sem ocupar o disco: o Windows pede o conteúdo
// quando alguém abre um deles (Cloud Files API, ADR 0006). Cada arquivo assim, o marcador, guarda o
// ID e a ETag do que representa.
package sobdemanda

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"
)

// ErrIndisponivel: este Windows, ou o disco da pasta, não tem arquivos sob demanda.
var ErrIndisponivel = errors.New("arquivos sob demanda não existem neste computador")

// Buscar devolve o conteúdo do item, do byte de até o fim, se a ETag ainda for esta.
type Buscar func(ctx context.Context, id, etag string, de int64) (io.ReadCloser, error)

// Arquivo é o que o marcador mostra.
type Arquivo struct {
	ID, Etag string
	Tamanho  int64
	Mtime    time.Time
}

// bloco é quanto vai ao Windows por vez. Precisa ser múltiplo de 4096.
const bloco = 1 << 20

func (a Arquivo) identidade() []byte { return []byte(a.ID + "\n" + a.Etag) }

func lerIdentidade(b []byte) (id, etag string, ok bool) {
	id, etag, ok = strings.Cut(string(b), "\n")
	return id, etag, ok && id != "" && len(etag) == 64
}
