// Package cofre guarda a senha de app fora dos arquivos de configuração: no Windows, no
// Gerenciador de Credenciais, cifrada com a conta da pessoa.
package cofre

import "errors"

var ErrSemSenha = errors.New("nenhuma senha guardada: rode conceito-sync entrar")

// Uma entrada por servidor e usuário, para trocar de conta não apagar a outra.
func alvo(servidor, usuario string) string {
	return "ConceitoCloud:" + usuario + "@" + servidor
}
