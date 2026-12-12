package bandeja

import "strings"

func (s sistemaReal) iniciaJunto() (bool, error)    { return IniciaComWindows() }
func (s sistemaReal) iniciarJunto(ligar bool) error { return IniciarComWindows(ligar, s.argumentos...) }

func ehEndereco(alvo string) bool {
	return strings.HasPrefix(alvo, "https://") || strings.HasPrefix(alvo, "http://")
}
