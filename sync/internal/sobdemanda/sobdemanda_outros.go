//go:build !windows

package sobdemanda

// Pasta só existe no Windows.
type Pasta struct{}

func Abrir(string, string, Buscar, func(string)) (*Pasta, error) { return nil, ErrIndisponivel }
func (*Pasta) Fechar()                                           {}
func (*Pasta) Criar(string, Arquivo) error                       { return ErrIndisponivel }
func (*Pasta) Liberar(string, Arquivo, func() (string, error)) error {
	return ErrIndisponivel
}

// Registrada, Desfazer e Etag só têm o que responder no Windows.
func Registrada(string) bool     { return false }
func Desfazer(string) error      { return nil }
func Etag(string) (string, bool) { return "", false }
