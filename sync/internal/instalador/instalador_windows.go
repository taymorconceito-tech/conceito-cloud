package instalador

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"conceito-cloud/sync/internal/bandeja"
)

const (
	nomeVisivel = "Conceito Cloud"
	// chaveApps é a lista "Aplicativos instalados" desta conta do Windows.
	chaveApps = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ConceitoCloud`
)

// VersaoInstalada é vazia se o programa não foi instalado por aqui.
func VersaoInstalada() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, chaveApps, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("DisplayVersion")
	return v
}

// Instalar instala ou atualiza. O programa já precisa estar fechado.
func Instalar(versao string) error {
	dir, err := Diretorio()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	destino, err := colocarPrograma(exe, dir)
	if err != nil {
		return err
	}
	icone := filepath.Join(dir, nomeDoIcone)
	if err := os.WriteFile(icone, bandeja.Icone(), 0o600); err != nil {
		return err
	}
	// Primeiro a entrada que permite desinstalar: se o atalho falhar, dá para desfazer.
	if err := registrar(dir, destino, icone, versao); err != nil {
		return fmt.Errorf("não consegui registrar o programa no Windows: %w", err)
	}
	atalho, err := caminhoDoAtalho()
	if err == nil {
		err = criarAtalho(atalho, destino, dir, icone)
	}
	if err != nil {
		return fmt.Errorf("não consegui criar o atalho no menu Iniciar: %w", err)
	}
	return nil
}

func registrar(dir, destino, icone, versao string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, chaveApps, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for _, v := range [][2]string{
		{"DisplayName", nomeVisivel}, {"DisplayVersion", versao}, {"Publisher", nomeVisivel},
		{"DisplayIcon", icone}, {"InstallLocation", dir}, {"UninstallString", `"` + destino + `" desinstalar`},
	} {
		if err := k.SetStringValue(v[0], v[1]); err != nil {
			return err
		}
	}
	for _, nome := range []string{"NoModify", "NoRepair"} {
		if err := k.SetDWordValue(nome, 1); err != nil {
			return err
		}
	}
	info, err := os.Stat(destino)
	if err != nil {
		return err
	}
	return k.SetDWordValue("EstimatedSize", uint32(info.Size()>>10))
}

func caminhoDoAtalho() (string, error) {
	menu, err := windows.KnownFolderPath(windows.FOLDERID_Programs, windows.KF_FLAG_CREATE)
	if err != nil {
		return "", err
	}
	return filepath.Join(menu, nomeVisivel+".lnk"), nil
}

// Abrir abre o programa instalado, como um clique duplo, com um comando opcional.
func Abrir(comando ...string) error {
	dir, err := Diretorio()
	if err != nil {
		return err
	}
	programa, err := windows.UTF16PtrFromString(filepath.Join(dir, nomeDoPrograma))
	if err != nil {
		return err
	}
	pasta, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	argumentos, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(comando))
	if err != nil {
		return err
	}
	return comCOM(func() error {
		return windows.ShellExecute(0, nil, programa, argumentos, pasta, windows.SW_SHOWNORMAL)
	})
}

// Desinstalar tira tudo o que o programa pôs no Windows, menos a pasta sincronizada. dirDaConta é
// config.Diretorio. O programa já precisa estar fechado, e a conta, esquecida.
func Desinstalar(dirDaConta string) error {
	dir, err := Diretorio()
	if err != nil {
		return err
	}
	if err := bandeja.IniciarComWindows(false); err != nil {
		return err
	}
	atalho, err := caminhoDoAtalho()
	if err != nil {
		return err
	}
	if err := os.Remove(atalho); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := errors.Join(limpar(dirDaConta), limpar(dir)); err != nil {
		return err
	}
	programa := filepath.Join(dir, nomeDoPrograma)
	if err := os.Remove(programa); err != nil && !errors.Is(err, fs.ErrNotExist) {
		// É este mesmo processo, e o Windows não apaga um programa aberto. Nos temporários ele
		// não atrapalha, e a limpeza do Windows o leva.
		fora := filepath.Join(os.TempDir(), fmt.Sprintf("conceito-sync-removido-%d.exe", os.Getpid()))
		if err := os.Rename(programa, fora); err != nil {
			return fmt.Errorf("não consegui remover %s: %w", programa, err)
		}
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, chaveApps); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	// Só saem se estiverem vazias.
	_ = os.Remove(dirDaConta)
	_ = os.Remove(dir)
	return nil
}
