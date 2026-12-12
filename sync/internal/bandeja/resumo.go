package bandeja

import (
	"time"

	"conceito-cloud/sync/internal/modelo"
)

// Resumo é o estado em palavras, igual no menu do ícone e na janela.
type Resumo struct {
	// Figura é ok, sincronizando, pausado, sem-conexao ou atencao.
	Figura, Titulo, Detalhe string
}

func Resumir(s modelo.Status, agora time.Time) Resumo {
	v := montar(s, agora)
	r := Resumo{Figura: [...]string{
		figuraOk: "ok", figuraSincronizando: "sincronizando", figuraPausado: "pausado",
		figuraSemConexao: "sem-conexao", figuraAtencao: "atencao",
	}[v.figura], Titulo: v.titulo, Detalhe: limpar(s.Detalhe)}
	if r.Detalhe == "" && !s.Ultima.IsZero() && s.Estado != modelo.Sincronizando {
		r.Detalhe = "Última sincronização: " + quando(s.Ultima, agora)
	}
	return r
}

// Abrir mostra uma pasta ou uma página no programa padrão da pessoa.
func Abrir(alvo string) error { return sistemaReal{}.abrir(alvo) }
