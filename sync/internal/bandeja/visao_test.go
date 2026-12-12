package bandeja

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"conceito-cloud/sync/internal/modelo"
)

var meioDia = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func avisos(n int) (a []modelo.Aviso) {
	for i := range n {
		a = append(a, modelo.Aviso{Caminho: fmt.Sprintf("Empresa/%d.txt", i), Motivo: "o nome está vazio"})
	}
	return a
}

func TestMontarEstados(t *testing.T) {
	casos := []struct {
		s      modelo.Status
		figura figura
		titulo string
		ativos []item // além de pasta, web e sair
	}{
		{modelo.Status{}, figuraSincronizando, "Preparando a sincronização", []item{itemPausar}},
		{modelo.Status{Estado: "novo"}, figuraSincronizando, "Preparando a sincronização", []item{itemPausar}},
		{modelo.Status{Estado: modelo.Sincronizado}, figuraOk, "Tudo sincronizado", []item{itemSincronizar, itemPausar}},
		{modelo.Status{Estado: modelo.Sincronizado, Avisos: avisos(1)}, figuraOk, "Tudo sincronizado, menos 1 item", []item{itemSincronizar, itemPausar, itemAvisos}},
		{modelo.Status{Estado: modelo.Sincronizado, Avisos: avisos(3)}, figuraOk, "Tudo sincronizado, menos 3 itens", []item{itemSincronizar, itemPausar, itemAvisos}},
		{modelo.Status{Estado: modelo.Sincronizando}, figuraSincronizando, "Procurando mudanças", []item{itemPausar}},
		{modelo.Status{Estado: modelo.Sincronizando, Pendentes: 1}, figuraSincronizando, "Enviando e baixando: falta 1", []item{itemPausar}},
		{modelo.Status{Estado: modelo.Sincronizando, Pendentes: 12}, figuraSincronizando, "Enviando e baixando: faltam 12", []item{itemPausar}},
		// Exclusoes fora de AguardandoConfirmacao não abre a pergunta.
		{modelo.Status{Estado: modelo.Pausado, Exclusoes: 60}, figuraPausado, "Pausado", []item{itemRetomar}},
		{modelo.Status{Estado: modelo.SemConexao}, figuraSemConexao, "Sem conexão. O Tailscale está ligado?", []item{itemSincronizar, itemPausar}},
		{modelo.Status{Estado: modelo.ComErro}, figuraAtencao, "Não consegui sincronizar", []item{itemSincronizar, itemPausar}},
		{modelo.Status{Estado: modelo.AguardandoConfirmacao, Exclusoes: 1}, figuraAtencao, "1 exclusão espera sua confirmação", []item{itemTrazer, itemExcluir}},
		{modelo.Status{Estado: modelo.AguardandoConfirmacao, Exclusoes: 60}, figuraAtencao, "60 exclusões esperam sua confirmação", []item{itemTrazer, itemExcluir}},
	}
	for _, c := range casos {
		v := montar(c.s, meioDia)
		if v.figura != c.figura || v.titulo != c.titulo || v.itens[itemEstado] != (linha{visivel: true, texto: c.titulo}) {
			t.Errorf("%+v: veio figura %d, %q", c.s, v.figura, v.titulo)
		}
		quer := map[item]bool{itemPasta: true, itemWeb: true, itemSair: true}
		for _, i := range c.ativos {
			quer[i] = true
		}
		for i, l := range v.itens {
			if (l.visivel && l.ativo) != quer[item(i)] {
				t.Errorf("%q: item %d (%q) ativo=%v", c.titulo, i, l.texto, l.visivel && l.ativo)
			}
			if l.visivel && l.texto == "" {
				t.Errorf("%q: item %d sem texto", c.titulo, i)
			}
		}
		if v.itens[itemPausar].visivel == v.itens[itemRetomar].visivel {
			t.Errorf("%q: pausar e retomar juntos", c.titulo)
		}
	}
}

func TestTextosDaExclusao(t *testing.T) {
	for n, quer := range map[int][3]string{
		1:  {"Trazer o item de volta", "Excluir 1 item nos dois lados…", "Excluir 1 item neste"},
		60: {"Trazer os 60 itens de volta", "Excluir 60 itens nos dois lados…", "Excluir 60 itens neste"},
	} {
		v := montar(modelo.Status{Estado: modelo.AguardandoConfirmacao, Exclusoes: n}, meioDia)
		if v.itens[itemTrazer].texto != quer[0] || v.itens[itemExcluir].texto != quer[1] || !strings.HasPrefix(textoDaConfirmacao(n), quer[2]) {
			t.Errorf("%d: %q, %q, %q", n, v.itens[itemTrazer].texto, v.itens[itemExcluir].texto, textoDaConfirmacao(n))
		}
	}
}

func TestMontarAvisos(t *testing.T) {
	for _, c := range []struct {
		n, linhas    int
		titulo, mais string
	}{
		{0, 0, "", ""},
		{1, 1, "1 item ficou de fora", ""},
		{maxAvisos, maxAvisos, "10 itens ficaram de fora", ""},
		{maxAvisos + 7, maxAvisos, "17 itens ficaram de fora", "e mais 7"},
	} {
		v := montar(modelo.Status{Estado: modelo.Sincronizado, Avisos: avisos(c.n)}, meioDia)
		linhas := 0
		for i := range item(maxAvisos) {
			if v.itens[itemAviso+i].visivel {
				linhas++
			}
		}
		if linhas != c.linhas || v.itens[itemAvisos].texto != c.titulo || v.itens[itemMaisAvisos].texto != c.mais {
			t.Errorf("%d avisos: %d linhas, %q, %q", c.n, linhas, v.itens[itemAvisos].texto, v.itens[itemMaisAvisos].texto)
		}
	}
	for quer, a := range map[string]modelo.Aviso{
		"Empresa/a b.txt: ruim":               {Caminho: "Empresa/a\n\x00b.txt", Motivo: "ruim"},
		"Empresa/gpj.exe":                     {Caminho: "Empresa/\u202egpj.exe"},
		"só o motivo":                         {Motivo: "só o motivo"},
		"…" + strings.Repeat("😀", 24) + ": x": {Caminho: "Empresa/" + strings.Repeat("😀", 40), Motivo: "x"},
	} {
		if got := textoDoAviso(a); got != quer {
			t.Errorf("veio %q, queria %q", got, quer)
		}
	}
}

// Conta alocações, e não tempo, para não depender da máquina.
func TestAvisoComCaminhoEnormeNaoPesa(t *testing.T) {
	a := modelo.Aviso{Caminho: strings.Repeat("a", 4000), Motivo: "x"}
	if n := testing.AllocsPerRun(1, func() { textoDoAviso(a) }); n > 50 {
		t.Errorf("%.0f alocações para um aviso", n)
	}
	if got, quer := textoDoAviso(a), "…"+strings.Repeat("a", limiteCaminho-1)+": x"; got != quer {
		t.Errorf("veio %q", got)
	}
}

func TestDica(t *testing.T) {
	ontem := meioDia.Add(-24 * time.Hour)
	for quer, s := range map[string]modelo.Status{
		"Conceito Cloud\nPausado": {Estado: modelo.Pausado},
		"Conceito Cloud\nTudo sincronizado\nÚltima sincronização: hoje às 11:30":     {Estado: modelo.Sincronizado, Ultima: meioDia.Add(-30 * time.Minute)},
		"Conceito Cloud\nTudo sincronizado\nÚltima sincronização: 10/12 às 12:00":    {Estado: modelo.Sincronizado, Ultima: ontem},
		"Conceito Cloud\nNão consegui sincronizar\nA senha de app foi revogada. (1)": {Estado: modelo.ComErro, Ultima: ontem, Detalhe: "A senha de app\nfoi revogada. (1)"},
	} {
		if got := montar(s, meioDia).dica; got != quer {
			t.Errorf("veio %q, queria %q", got, quer)
		}
	}
	// Cada deslocamento faz o limite cair num ponto diferente do par UTF-16.
	for i := range 4 {
		d := montar(modelo.Status{Estado: modelo.ComErro, Detalhe: strings.Repeat("a", i) + strings.Repeat("😀", 200)}, meioDia).dica
		if n := tamanho(d); n > limiteDica || n < limiteDica-1 || !utf8.ValidString(d) || !strings.HasSuffix(d, "😀…") {
			t.Errorf("dica de %d unidades: %q", n, d)
		}
	}
	if s := strings.Repeat("a", limiteDica); cortar(s, limiteDica) != s {
		t.Error("cortou o que cabia")
	}
}
