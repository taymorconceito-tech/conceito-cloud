package tunel

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// achar usa só o ssh do próprio Windows: um do PATH poderia ser de qualquer lugar.
func achar(programa string) (string, error) {
	sistema, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	p := filepath.Join(sistema, "OpenSSH", programa+".exe")
	if i, err := os.Stat(p); err != nil || i.IsDir() {
		return "", ErrSemSSH
	}
	return p, nil
}

// esconder evita a janela preta que todo programa de terminal abre.
func esconder(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// iniciarPreso liga a vida do ssh à nossa: se o programa for encerrado à força, o Windows fecha o ssh
// junto, e a porta não fica presa.
func iniciarPreso(cmd *exec.Cmd) (soltar func(), err error) {
	trabalho, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	soltar = func() { _ = windows.CloseHandle(trabalho) }
	limites := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limites.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(trabalho, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limites)), uint32(unsafe.Sizeof(limites))); err != nil {
		soltar()
		return nil, err
	}
	esconder(cmd)
	if err = cmd.Start(); err != nil {
		soltar()
		return nil, err
	}
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(trabalho, p)
		_ = windows.CloseHandle(p)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		soltar()
		return nil, err
	}
	return soltar, nil
}

// soDoDono: no Windows o ssh-keygen já cria a chave só para a pessoa.
func soDoDono(string) error { return nil }
