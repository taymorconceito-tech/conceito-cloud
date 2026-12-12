package bandeja

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	chaveRun = `Software\Microsoft\Windows\CurrentVersion\Run`
	// chaveAprovados guarda o que a pessoa desligou no Gerenciador de Tarefas.
	chaveAprovados = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	valorRun       = "ConceitoCloud"
)

// IniciaComWindows diz se este executável está marcado para abrir quando a pessoa entra no Windows.
func IniciaComWindows() (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	comando, err := lerValor(chaveRun, func(k registry.Key) (string, error) {
		s, _, err := k.GetStringValue(valorRun)
		return s, err
	})
	if err != nil {
		return false, err
	}
	// Se o programa mudou de lugar, o registro antigo não vale mais.
	entreAspas := `"` + exe + `"`
	if len(comando) < len(entreAspas) || !strings.EqualFold(comando[:len(entreAspas)], entreAspas) {
		return false, nil
	}
	marca, err := lerValor(chaveAprovados, func(k registry.Key) (string, error) {
		b, _, err := k.GetBinaryValue(valorRun)
		return string(b), err
	})
	if err != nil {
		return false, err
	}
	// O primeiro byte é ímpar quando está desligado lá.
	return marca == "" || marca[0]&1 == 0, nil
}

// lerValor devolve vazio se a chave ou o valor não existirem.
func lerValor(caminho string, ler func(registry.Key) (string, error)) (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, caminho, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		var s string
		if s, err = ler(k); err == nil {
			return s, nil
		}
	}
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return "", err
}

// IniciarComWindows liga ou desliga a abertura automática, só para a conta atual do Windows.
// argumentos vão depois do executável.
func IniciarComWindows(ligar bool, argumentos ...string) error {
	if !ligar {
		return apagarValor(chaveRun)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	comando := `"` + exe + `"`
	for _, a := range argumentos {
		comando += " " + windows.EscapeArg(a)
	}
	if tamanho(comando) > 260 {
		return errors.New("o caminho do programa é longo demais para o Windows abrir sozinho")
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, chaveRun, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue(valorRun, comando); err != nil {
		return err
	}
	// A pessoa acabou de pedir: vale mais que ter desligado antes no Gerenciador de Tarefas.
	return apagarValor(chaveAprovados)
}

func apagarValor(caminho string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, caminho, registry.SET_VALUE)
	if err == nil {
		defer k.Close()
		err = k.DeleteValue(valorRun)
	}
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
