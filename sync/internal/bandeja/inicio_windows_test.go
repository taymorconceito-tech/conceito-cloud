package bandeja

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Usa o registro de verdade e devolve como estava.
func TestInicioComWindows(t *testing.T) {
	if antes, err := IniciaComWindows(); err != nil || antes {
		t.Skipf("já configurado aqui: %v, %v", antes, err)
	}
	t.Cleanup(func() { _ = IniciarComWindows(false) })
	for _, ligar := range []bool{true, true, false, false} {
		if err := IniciarComWindows(ligar, "bandeja"); err != nil {
			t.Fatal(err)
		}
		if got, err := IniciaComWindows(); err != nil || got != ligar {
			t.Fatalf("veio %v, %v; queria %v", got, err, ligar)
		}
	}
	// Desligado no Gerenciador de Tarefas.
	if err := IniciarComWindows(true); err != nil {
		t.Fatal(err)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, chaveAprovados, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	defer apagarValor(chaveAprovados)
	if err := k.SetBinaryValue(valorRun, []byte{3, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if got, err := IniciaComWindows(); err != nil || got {
		t.Errorf("ignorou o Gerenciador de Tarefas: %v, %v", got, err)
	}
}
