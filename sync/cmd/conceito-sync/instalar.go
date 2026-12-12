package main

import (
	"errors"
	"fmt"
	"io"

	"conceito-cloud/sync/internal/bandeja"
	"conceito-cloud/sync/internal/cofre"
	"conceito-cloud/sync/internal/config"
	"conceito-cloud/sync/internal/instalador"
	"conceito-cloud/sync/internal/nuvem"
)

var errNaoFechou = errors.New("o programa está aberto e não fechou. Clique no ícone ao lado do relógio, escolha Sair e tente de novo")

// instalar põe o programa no lugar e o abre. Na primeira vez, ele pede a conta.
func instalar(saida io.Writer) error {
	pergunta := "Instalar a Conceito Cloud neste computador?"
	if v := instalador.VersaoInstalada(); v != "" {
		pergunta = fmt.Sprintf("Trocar a Conceito Cloud %s pela %s?\n\nA conta e os arquivos continuam como estão.", v, nuvem.Versao)
	}
	if !perguntarNaJanela(pergunta) {
		return nil
	}
	fmt.Fprintln(saida, "Instalando a Conceito Cloud. Aguarde...")
	if err := fecharPrograma(); err != nil {
		return err
	}
	if err := instalador.Instalar(nuvem.Versao); err != nil {
		return err
	}
	fmt.Fprintln(saida, "Instalada. O atalho fica no menu Iniciar.")
	return instalador.Abrir()
}

func desinstalar(saida io.Writer) error {
	if !perguntarNaJanela("Remover a Conceito Cloud deste computador?\n\nOs arquivos da pasta sincronizada ficam, mas param de ser atualizados.") {
		return nil
	}
	fmt.Fprintln(saida, "Removendo a Conceito Cloud. Aguarde...")
	if err := fecharPrograma(); err != nil {
		return err
	}
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	if c, err := config.Ler(dir); err == nil {
		if err := cofre.Apagar(c.Servidor, c.Usuario); err != nil {
			return err
		}
	}
	if err := instalador.Desinstalar(dir); err != nil {
		return err
	}
	avisarNaJanela(saida, "A Conceito Cloud foi removida. Para terminar, revogue a senha de app deste computador na nuvem, em Configurações.")
	return nil
}

func fecharPrograma() error {
	dir, err := config.Diretorio()
	if err != nil {
		return err
	}
	if err := bandeja.PedirSaida(dir); errors.Is(err, bandeja.ErrJaRodando) {
		return errNaoFechou
	} else if err != nil {
		return err
	}
	return nil
}
