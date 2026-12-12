package decisao

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

// Nas tabelas, "1 a.txt=v1" é o arquivo a.txt de ID 1 e conteúdo v1, e "1 P" (sem "=") é a pasta P.
// Aqui no computador não há ID. Tudo fica no espaço Empresa.
func lerNo(linha string, comID bool) *noSim {
	n := &noSim{pasta: true}
	if comID {
		n.id, linha, _ = strings.Cut(linha, " ")
	}
	nome, conteudo, arquivo := strings.Cut(linha, "=")
	n.caminho, n.conteudo, n.pasta = "Empresa/"+nome, conteudo, !arquivo
	return n
}

func montar(base, local, nuvem, incertos []string) *simulador {
	s := novoSimulador()
	for _, l := range base {
		n := lerNo(l, true)
		s.base[n.id] = modelo.Base{ID: n.id, Caminho: n.caminho, Pasta: n.pasta, Etag: hashDe(n), Tamanho: int64(len(n.conteudo))}
		s.naNuvem[n.conteudo] = true
	}
	for _, l := range local {
		n := lerNo(l, false)
		s.local[modelo.Chave(n.caminho)] = n
	}
	for _, l := range nuvem {
		n := lerNo(l, true)
		k := modelo.Chave(n.caminho)
		if s.nuvem[k] != nil {
			k = n.caminho // a nuvem não deixaria, mas o motor não pode contar com isso
		}
		s.nuvem[k] = n
		s.naNuvem[n.conteudo] = true
	}
	for _, c := range incertos {
		s.incertos = append(s.incertos, "Empresa/"+c)
	}
	return s
}

// curta descreve a ação inteira, sem o que se repete em todas.
func curta(a modelo.Acao) string {
	s := string(a.Tipo) + " " + strings.TrimPrefix(a.Caminho, "Empresa/")
	if a.Pasta {
		s += "/"
	}
	if a.Destino != "" {
		s += " > " + strings.TrimPrefix(a.Destino, "Empresa/")
	}
	if a.ID != "" {
		s += " #" + a.ID
	}
	if a.Etag != "" {
		s += " etag=" + strings.TrimPrefix(a.Etag, "h:")
	}
	if a.Hash != "" {
		s += " hash=" + strings.TrimPrefix(a.Hash, "h:")
	}
	return s
}

type l = []string

var tabela = []struct {
	nome                         string
	base, local, nuvem, incertos []string
	quer                         []string
	avisos                       []string // caminhos
	// parcial: sobra algo que não pode ser igualado (avisos, incertos).
	parcial bool
}{
	// As linhas do ADR.
	{nome: "nada mudou", base: l{"1 a=v1", "2 P"}, local: l{"a=v1", "P"}, nuvem: l{"1 a=v1", "2 P"}},
	{nome: "mudou aqui", base: l{"1 a=v1"}, local: l{"a=v2"}, nuvem: l{"1 a=v1"}, quer: l{
		"enviar a #1 etag=v1 hash=v2",
	}},
	{nome: "mudou na nuvem", base: l{"1 a=v1"}, local: l{"a=v1"}, nuvem: l{"1 a=v2"}, quer: l{
		"baixar a #1 etag=v2 hash=v1",
	}},
	{nome: "mudou nos dois", base: l{"1 a.txt=v1"}, local: l{"a.txt=v2"}, nuvem: l{"1 a.txt=v3"}, quer: l{
		"separar-conflito a.txt > a (conflito de Ana 2026-12-11 1430).txt hash=v2",
		"baixar a.txt #1 etag=v3",
		"enviar a (conflito de Ana 2026-12-11 1430).txt hash=v2",
	}},
	{nome: "mudou nos dois para o mesmo", base: l{"1 a=v1"}, local: l{"a=v2"}, nuvem: l{"1 a=v2"}, quer: l{
		"registrar a #1 etag=v2 hash=v2",
	}},
	{nome: "apagou aqui", base: l{"1 a=v1"}, nuvem: l{"1 a=v1"}, quer: l{
		"excluir-remoto a #1 etag=v1",
	}},
	{nome: "apagou na nuvem", base: l{"1 a=v1"}, local: l{"a=v1"}, quer: l{
		"excluir-local a #1 hash=v1",
	}},
	{nome: "apagou aqui, mudou na nuvem", base: l{"1 a=v1"}, nuvem: l{"1 a=v2"}, quer: l{
		"baixar a #1 etag=v2",
	}},
	{nome: "mudou aqui, apagou na nuvem", base: l{"1 a=v1"}, local: l{"a=v2"}, quer: l{
		"esquecer a #1",
		"enviar a hash=v2",
	}},
	{nome: "sumiu dos dois", base: l{"1 a=v1", "2 P"}, quer: l{
		"esquecer a #1",
		"esquecer P/ #2",
	}},
	{nome: "novo aqui", local: l{"a=v1"}, quer: l{
		"enviar a hash=v1",
	}},
	{nome: "novo na nuvem", nuvem: l{"1 a=v1"}, quer: l{
		"baixar a #1 etag=v1",
	}},
	{nome: "sem base, igual nos dois", local: l{"a=v1", "P"}, nuvem: l{"1 a=v1", "2 P"}, quer: l{
		"registrar a #1 etag=v1 hash=v1",
		"registrar P/ #2",
	}},
	{nome: "sem base, diferente", local: l{"a.txt=v1"}, nuvem: l{"1 a.txt=v2"}, quer: l{
		"separar-conflito a.txt > a (conflito de Ana 2026-12-11 1430).txt hash=v1",
		"baixar a.txt #1 etag=v2",
		"enviar a (conflito de Ana 2026-12-11 1430).txt hash=v1",
	}},
	{nome: "sem base, só maiúsculas diferem", local: l{"A=v1"}, nuvem: l{"1 a=v1"}, quer: l{
		"registrar A #1 etag=v1 hash=v1",
		"mover-local A > a #1 hash=v1",
	}},

	// Movimentos.
	{nome: "renomeou aqui", base: l{"1 a=v1"}, local: l{"b=v1"}, nuvem: l{"1 a=v1"}, quer: l{
		"mover-remoto a > b #1 etag=v1",
	}},
	{nome: "renomeou na nuvem", base: l{"1 a=v1"}, local: l{"a=v1"}, nuvem: l{"1 b=v1"}, quer: l{
		"mover-local a > b #1 hash=v1",
	}},
	{nome: "só maiúsculas aqui", base: l{"1 a=v1", "2 p", "3 p/x=v"}, local: l{"A=v1", "P", "P/x=v"}, nuvem: l{"1 a=v1", "2 p", "3 p/x=v"}, quer: l{
		"mover-remoto a > A #1 etag=v1",
		"mover-remoto p/ > P #2",
	}},
	{nome: "só maiúsculas na nuvem", base: l{"1 a=v1", "2 p", "3 p/x=v"}, local: l{"a=v1", "p", "p/x=v"}, nuvem: l{"1 A=v1", "2 P", "3 P/x=v"}, quer: l{
		"mover-local a > A #1 hash=v1",
		"mover-local p/ > P #2",
	}},
	{nome: "renomeou aqui e editou lá", base: l{"1 a=v1"}, local: l{"b=v1"}, nuvem: l{"1 a=v2"}, quer: l{
		"mover-remoto a > b #1 etag=v2",
		"baixar b #1 etag=v2 hash=v1",
	}},
	{nome: "renomeou lá e editou aqui", base: l{"1 a=v1"}, local: l{"a=v2"}, nuvem: l{"1 b=v1"}, quer: l{
		"mover-local a > b #1 hash=v2",
		"enviar b #1 etag=v1 hash=v2",
	}},
	{nome: "renomeou e editou lá", base: l{"1 a=v1"}, local: l{"a=v1"}, nuvem: l{"1 b=v2"}, quer: l{
		"mover-local a > b #1 hash=v1",
		"baixar b #1 etag=v2 hash=v1",
	}},
	{nome: "renomeou e editou aqui", base: l{"1 a=v1"}, local: l{"b=v2"}, nuvem: l{"1 a=v1"}, quer: l{
		"enviar b hash=v2",
		"excluir-remoto a #1 etag=v1",
	}},
	{nome: "renomeou lá, editou nos dois", base: l{"1 a=v1"}, local: l{"a=v2"}, nuvem: l{"1 b=v3"}, quer: l{
		"separar-conflito a > b (conflito de Ana 2026-12-11 1430) hash=v2",
		"baixar b #1 etag=v3",
		"enviar b (conflito de Ana 2026-12-11 1430) hash=v2",
	}},
	{nome: "moveu nos dois para o mesmo lugar", base: l{"1 a=v1"}, local: l{"b=v1"}, nuvem: l{"1 b=v1"}, quer: l{
		"registrar b #1 etag=v1 hash=v1",
	}},
	{nome: "moveu nos dois para lugares diferentes", base: l{"1 a=v1"}, local: l{"b=v1"}, nuvem: l{"1 c=v1"}, quer: l{
		"mover-local b > c #1 hash=v1",
	}},
	{nome: "renomeou aqui e apagou lá", base: l{"1 a=v1"}, local: l{"b=v1"}, quer: l{
		"excluir-local b #1 hash=v1",
	}},
	{nome: "renomeou lá e apagou aqui", base: l{"1 a=v1"}, nuvem: l{"1 b=v1"}, quer: l{
		"excluir-remoto b #1 etag=v1",
	}},
	{nome: "renomeou aqui para um nome novo lá", base: l{"1 a=v1"}, local: l{"b=v1"}, nuvem: l{"1 a=v1", "2 b=v2"}, quer: l{
		"mover-local b > b (conflito de Ana 2026-12-11 1430) #1 hash=v1",
		"mover-remoto a > b (conflito de Ana 2026-12-11 1430) #1 etag=v1",
		"baixar b #2 etag=v2",
	}},
	{nome: "ambíguo: dois iguais sumiram, um apareceu", base: l{"1 a=v", "2 b=v"}, local: l{"c=v"}, nuvem: l{"1 a=v", "2 b=v"}, quer: l{
		"enviar c hash=v",
		"excluir-remoto a #1 etag=v",
		"excluir-remoto b #2 etag=v",
	}},
	{nome: "ambíguo, mas o nome desempata", base: l{"1 a=v", "2 b=v", "3 P"}, local: l{"P", "P/a=v", "P/b=v"}, nuvem: l{"1 a=v", "2 b=v", "3 P"}, quer: l{
		"mover-remoto a > P/a #1 etag=v",
		"mover-remoto b > P/b #2 etag=v",
	}},
	{nome: "vazio renomeado não é movimento", base: l{"1 a="}, local: l{"b="}, nuvem: l{"1 a="}, quer: l{
		"enviar b hash=",
		"excluir-remoto a #1 etag=",
	}},
	{nome: "vazio movido com o mesmo nome", base: l{"1 a=", "2 P"}, local: l{"P", "P/a="}, nuvem: l{"1 a=", "2 P"}, quer: l{
		"mover-remoto a > P/a #1 etag=",
	}},
	{nome: "copiou: o original continua", base: l{"1 a=v1"}, local: l{"a=v1", "b=v1"}, nuvem: l{"1 a=v1"}, quer: l{
		"enviar b hash=v1",
	}},
	{nome: "moveu para pasta nova", base: l{"1 a=v1"}, local: l{"P", "P/Q", "P/Q/a=v1"}, nuvem: l{"1 a=v1"}, quer: l{
		"criar-pasta-remota P/",
		"criar-pasta-remota P/Q/",
		"mover-remoto a > P/Q/a #1 etag=v1",
	}},
	{nome: "moveu para pasta nova na nuvem", base: l{"1 a=v1"}, local: l{"a=v1"}, nuvem: l{"1 P/a=v1", "2 P"}, quer: l{
		"criar-pasta-local P/ #2",
		"mover-local a > P/a #1 hash=v1",
	}},
	{nome: "trocou nomes aqui", base: l{"1 a=v1", "2 b=v2"}, local: l{"a=v2", "b=v1"}, nuvem: l{"1 a=v1", "2 b=v2"}, quer: l{
		"enviar a #1 etag=v1 hash=v2",
		"enviar b #2 etag=v2 hash=v1",
	}},
	{nome: "trocou nomes na nuvem", base: l{"1 a=v1", "2 b=v2"}, local: l{"a=v1", "b=v2"}, nuvem: l{"1 b=v1", "2 a=v2"}, quer: l{
		"mover-local b > b (movendo) #2 hash=v2",
		"mover-local a > b #1 hash=v1",
		"mover-local b (movendo) > a #2 hash=v2",
	}},
	{nome: "cadeia na nuvem", base: l{"1 a=v1", "2 b=v2"}, local: l{"a=v1", "b=v2"}, nuvem: l{"1 b=v1", "2 c=v2"}, quer: l{
		"mover-local b > c #2 hash=v2",
		"mover-local a > b #1 hash=v1",
	}},
	{nome: "cadeia aqui", base: l{"1 a=v1", "2 b=v2"}, local: l{"b=v1", "c=v2"}, nuvem: l{"1 a=v1", "2 b=v2"}, quer: l{
		"enviar b #2 etag=v2 hash=v1",
		"enviar c hash=v2",
		"excluir-remoto a #1 etag=v1",
	}},

	// Pastas.
	{nome: "árvore nova aqui", local: l{"P", "P/Q", "P/Q/a=v1"}, quer: l{
		"criar-pasta-remota P/",
		"criar-pasta-remota P/Q/",
		"enviar P/Q/a hash=v1",
	}},
	{nome: "árvore nova na nuvem", nuvem: l{"1 P/Q/a=v1", "2 P/Q", "3 P"}, quer: l{
		"criar-pasta-local P/ #3",
		"criar-pasta-local P/Q/ #2",
		"baixar P/Q/a #1 etag=v1",
	}},
	{nome: "pasta renomeada aqui", base: l{"1 P", "2 P/a=v1", "3 P/Q", "4 P/Q/b=v2"}, local: l{"R", "R/a=v1", "R/Q", "R/Q/b=v2"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/Q", "4 P/Q/b=v2"}, quer: l{
		"mover-remoto P/ > R #1",
	}},
	{nome: "pasta renomeada na nuvem", base: l{"1 P", "2 P/a=v1", "3 P/Q", "4 P/Q/b=v2"}, local: l{"P", "P/a=v1", "P/Q", "P/Q/b=v2"}, nuvem: l{"1 R", "2 R/a=v1", "3 R/Q", "4 R/Q/b=v2"}, quer: l{
		"mover-local P/ > R #1",
	}},
	{nome: "pasta movida aqui e, lá, criado, editado e excluído dentro", base: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 D"},
		local: l{"D", "D/P", "D/P/a=v1", "D/P/b=v2"}, nuvem: l{"1 P", "2 P/a=v3", "4 D", "5 P/n=v4"}, quer: l{
			"mover-remoto P/ > D/P #1",
			"baixar D/P/a #2 etag=v3 hash=v1",
			"baixar D/P/n #5 etag=v4",
			"excluir-local D/P/b #3 hash=v2",
		}},
	{nome: "pasta movida lá e, aqui, criado, editado e excluído dentro", base: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 D"},
		local: l{"D", "P", "P/a=v3", "P/n=v4"}, nuvem: l{"1 D/P", "2 D/P/a=v1", "3 D/P/b=v2", "4 D"}, quer: l{
			"mover-local P/ > D/P #1",
			"enviar D/P/a #2 etag=v1 hash=v3",
			"enviar D/P/n hash=v4",
			"excluir-remoto D/P/b #3 etag=v2",
		}},
	{nome: "pasta movida aqui com arquivo editado junto", base: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, local: l{"R", "R/a=v1", "R/b=v3"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, quer: l{
		"mover-remoto P/ > R #1",
		"enviar R/b #3 etag=v2 hash=v3",
	}},
	{nome: "pasta excluída aqui", base: l{"1 P", "2 P/a=v1", "3 P/Q"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/Q"}, quer: l{
		"excluir-remoto P/a #2 etag=v1",
		"excluir-remoto P/Q/ #3",
		"excluir-remoto P/ #1",
	}},
	{nome: "pasta excluída na nuvem", base: l{"1 P", "2 P/a=v1", "3 P/Q"}, local: l{"P", "P/a=v1", "P/Q"}, quer: l{
		"excluir-local P/a #2 hash=v1",
		"excluir-local P/Q/ #3",
		"excluir-local P/ #1",
	}},
	{nome: "pasta excluída aqui, novo dentro lá", base: l{"1 P", "2 P/a=v1"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/n=v2"}, quer: l{
		"criar-pasta-local P/ #1",
		"baixar P/n #3 etag=v2",
		"excluir-remoto P/a #2 etag=v1",
	}},
	{nome: "pasta excluída aqui, editado dentro lá", base: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, nuvem: l{"1 P", "2 P/a=v3", "3 P/b=v2"}, quer: l{
		"criar-pasta-local P/ #1",
		"baixar P/a #2 etag=v3",
		"excluir-remoto P/b #3 etag=v2",
	}},
	{nome: "pasta excluída lá, novo dentro aqui", base: l{"1 P", "2 P/a=v1"}, local: l{"P", "P/a=v1", "P/n=v2"}, quer: l{
		"esquecer P/ #1",
		"criar-pasta-remota P/",
		"enviar P/n hash=v2",
		"excluir-local P/a #2 hash=v1",
	}},
	{nome: "pasta excluída lá, editado dentro aqui", base: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, local: l{"P", "P/a=v3", "P/b=v2"}, quer: l{
		"esquecer P/ #1",
		"criar-pasta-remota P/",
		"esquecer P/a #2",
		"enviar P/a hash=v3",
		"excluir-local P/b #3 hash=v2",
	}},
	{nome: "cada lado pôs uma pasta dentro da outra", base: l{"1 A", "2 B", "3 A/x=v1", "4 B/y=v2"}, local: l{"B", "B/A", "B/A/x=v1", "B/y=v2"}, nuvem: l{"1 A", "2 A/B", "3 A/x=v1", "4 A/B/y=v2"}, quer: l{
		"mover-local B/A/ > A #1",
		"mover-local B/ > A/B #2",
	}},
	{nome: "arquivo virou pasta aqui", base: l{"1 x=v1"}, local: l{"x", "x/a=v2"}, nuvem: l{"1 x=v1"}, quer: l{
		"excluir-remoto x #1 etag=v1",
		"criar-pasta-remota x/",
		"enviar x/a hash=v2",
	}},
	{nome: "arquivo virou pasta na nuvem", base: l{"1 x=v1"}, local: l{"x=v1"}, nuvem: l{"2 x", "3 x/a=v2"}, quer: l{
		"excluir-local x #1 hash=v1",
		"criar-pasta-local x/ #2",
		"baixar x/a #3 etag=v2",
	}},
	{nome: "pasta virou arquivo aqui", base: l{"1 x", "2 x/a=v1"}, local: l{"x=v2"}, nuvem: l{"1 x", "2 x/a=v1"}, quer: l{
		"excluir-remoto x/a #2 etag=v1",
		"excluir-remoto x/ #1",
		"enviar x hash=v2",
	}},
	{nome: "arquivo aqui, pasta lá, sem base", local: l{"x=v1"}, nuvem: l{"1 x", "2 x/a=v2"}, quer: l{
		"separar-conflito x > x (conflito de Ana 2026-12-11 1430) hash=v1",
		"criar-pasta-local x/ #1",
		"baixar x/a #2 etag=v2",
		"enviar x (conflito de Ana 2026-12-11 1430) hash=v1",
	}},

	{nome: "renomeou a pasta aqui e criou outra no lugar", base: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, local: l{"P", "P/a=v3", "R", "R/a=v1", "R/b=v2"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, quer: l{
		"mover-remoto P/ > R #1",
		"criar-pasta-remota P/",
		"enviar P/a hash=v3",
	}},
	{nome: "o mesmo, com edição, novo e exclusão lá dentro", base: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 P/c=v3"}, local: l{"P", "P/n=v4", "R", "R/a=v1", "R/b=v2", "R/c=v3"}, nuvem: l{"1 P", "2 P/a=v5", "3 P/b=v2", "5 P/m=v6"}, quer: l{
		"mover-remoto P/ > R #1",
		"criar-pasta-remota P/",
		"baixar R/a #2 etag=v5 hash=v1",
		"baixar R/m #5 etag=v6",
		"enviar P/n hash=v4",
		"excluir-local R/c #4 hash=v3",
	}},
	{nome: "trocou duas pastas de nome aqui", base: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 Q", "5 Q/a=v3"}, local: l{"P", "P/a=v3", "Q", "Q/a=v1", "Q/b=v2"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 Q", "5 Q/a=v3"}, quer: l{
		"mover-remoto Q/ > Q (movendo) #4",
		"mover-remoto P/ > Q #1",
		"mover-remoto Q (movendo)/ > P #4",
	}},
	{nome: "cadeia de pastas aqui", base: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 Q", "5 Q/a=v3"}, local: l{"Q", "Q/a=v1", "Q/b=v2", "R", "R/a=v3"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 Q", "5 Q/a=v3"}, quer: l{
		"mover-remoto Q/ > R #4",
		"mover-remoto P/ > Q #1",
	}},
	{nome: "levou só parte da pasta", base: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 P/c=v3"}, local: l{"P", "P/c=v3", "R", "R/a=v1", "R/b=v2"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/b=v2", "4 P/c=v3"}, quer: l{
		"criar-pasta-remota R/",
		"mover-remoto P/a > R/a #2 etag=v1",
		"mover-remoto P/b > R/b #3 etag=v2",
	}},
	{nome: "levou um arquivo só para uma pasta nova", base: l{"1 P", "2 P/a=v1"}, local: l{"P", "R", "R/a=v1"}, nuvem: l{"1 P", "2 P/a=v1"}, quer: l{
		"criar-pasta-remota R/",
		"mover-remoto P/a > R/a #2 etag=v1",
	}},
	{nome: "pôs tudo numa subpasta nova", base: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, local: l{"P", "P/R", "P/R/a=v1", "P/R/b=v2"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, quer: l{
		"mover-remoto P/ > P (movendo) #1",
		"criar-pasta-remota P/",
		"mover-remoto P (movendo)/ > P/R #1",
	}},
	{nome: "copiou a pasta", base: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, local: l{"P", "P/a=v1", "P/b=v2", "R", "R/a=v1", "R/b=v2"}, nuvem: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, quer: l{
		"criar-pasta-remota R/",
		"enviar R/a hash=v1",
		"enviar R/b hash=v2",
	}},
	{nome: "a base não tem a pasta do meio", base: l{"1 D", "3 D/Q/c=v1"}, local: l{"D", "D/Q", "D/Q/c"}, nuvem: l{"1 E", "3 z=v1"}, quer: l{
		"mover-local D/ > E #1",
		"criar-pasta-remota E/Q/",
		"excluir-remoto z #3 etag=v1",
		"criar-pasta-remota E/Q/c/",
	}},

	// Incertos.
	{nome: "incerto mudado na nuvem", base: l{"1 a=v1"}, nuvem: l{"1 a=v2"}, incertos: l{"a"}, parcial: true},
	{nome: "incerto excluído na nuvem", base: l{"1 a=v1"}, incertos: l{"a"}, parcial: true},
	{nome: "incerto sumido de Itens não é exclusão", base: l{"1 a=v1"}, nuvem: l{"1 a=v1"}, incertos: l{"a"}, parcial: true},
	{nome: "incerto novo aqui", incertos: l{"a"}, parcial: true},
	{nome: "pasta incerta segura tudo abaixo", base: l{"1 P", "2 P/a=v1", "3 b=v2"}, nuvem: l{"1 P", "2 P/a=v1", "3 b=v2", "4 P/n=v3"}, incertos: l{"P"}, parcial: true, quer: l{
		"excluir-remoto b #3 etag=v2",
	}},
	{nome: "pasta excluída na nuvem com incerto dentro", base: l{"1 P", "2 P/a=v1", "3 P/b=v2"}, local: l{"P", "P/b=v2"}, incertos: l{"P/a"}, parcial: true, quer: l{
		"excluir-local P/b #3 hash=v2",
	}},
	{nome: "pasta movida na nuvem com incerto dentro", base: l{"1 P", "2 P/a=v1"}, local: l{"P"}, nuvem: l{"1 R", "2 R/a=v1"}, incertos: l{"P/a"}, parcial: true},
	{nome: "renomeou e abriu: o sumido pode ser o incerto", base: l{"1 a=v1"}, nuvem: l{"1 a=v1"}, incertos: l{"b"}, parcial: true},

	// Ignorados e nomes recusados.
	{nome: "ignorados nos dois lados", local: l{"desktop.ini=v1", "~$a.docx=v2", "x.tmp", "x.tmp/a=v3"}, nuvem: l{"1 Thumbs.db=v4", "2 y.tmp", "3 y.tmp/a=v5"}, parcial: true},
	{nome: "nome inválido na nuvem", nuvem: l{"1 a:b", "2 a:b/x=v1", "3 c=v2"}, avisos: l{"a:b"}, parcial: true, quer: l{
		"baixar c #3 etag=v2",
	}},
	{nome: "ganhou nome inválido na nuvem", base: l{"1 P", "2 P/x=v1"}, local: l{"P", "P/x=v1"}, nuvem: l{"1 con", "2 con/x=v1"}, avisos: l{"con"}, parcial: true},
	{nome: "dois na nuvem só diferem em maiúsculas", nuvem: l{"1 a=v1", "2 A=v2", "3 c=v3"}, avisos: l{"A", "a"}, parcial: true, quer: l{
		"baixar c #3 etag=v3",
	}},
	{nome: "um conhecido ganhou um gêmeo na nuvem", base: l{"1 a=v1"}, local: l{"a=v1"}, nuvem: l{"1 a=v1", "2 A=v2"}, avisos: l{"A", "a"}, parcial: true},
	{nome: "ganhou nome ignorado na nuvem", base: l{"1 a=v1"}, local: l{"a=v1"}, nuvem: l{"1 a.tmp=v1"}, avisos: l{"a.tmp"}, parcial: true},
}

func TestTabela(t *testing.T) {
	for _, c := range tabela {
		t.Run(c.nome, func(t *testing.T) {
			novo := func() *simulador { return montar(c.base, c.local, c.nuvem, c.incertos) }
			s := novo()
			p := s.planejar()
			var tem, avisos []string
			for _, a := range p.Acoes {
				tem = append(tem, curta(a))
			}
			for _, a := range p.Avisos {
				avisos = append(avisos, strings.TrimPrefix(a.Caminho, "Empresa/"))
			}
			if !slices.Equal(tem, c.quer) {
				t.Errorf("ações:\n  %s\nquero:\n  %s", strings.Join(tem, "\n  "), strings.Join(c.quer, "\n  "))
			}
			if !slices.Equal(avisos, c.avisos) {
				t.Errorf("avisos: %q, quero %q", avisos, c.avisos)
			}
			if c.parcial {
				for _, a := range p.Acoes {
					if err := s.executar(a); err != nil {
						t.Errorf("%s: %v", curta(a), err)
					}
				}
				if p := s.planejar(); len(p.Acoes) > 0 {
					t.Errorf("ainda falta: %v", p.Acoes)
				}
				return
			}
			// Parar em qualquer ponto e continuar depois dá certo, e nada de um lado só se perde.
			for ate := range len(p.Acoes) + 1 {
				s := novo()
				antes := s.conteudos()
				if err := s.terminar(p.Acoes[:ate]); err != nil {
					t.Fatalf("parando em %d: %v", ate, err)
				}
				depois := s.conteudos()
				for x := range antes {
					if b := slices.Concat(s.lixeira, s.lixeiraLocal); !depois[x] && !slices.Contains(b, x) && !s.naNuvem[x] {
						t.Errorf("parando em %d: sumiu %q", ate, x)
					}
				}
			}
		})
	}
}

// terminar executa as ações e depois quantos ciclos forem precisos, até os lados ficarem iguais.
func (s *simulador) terminar(acoes []modelo.Acao) error {
	for range 5 {
		for _, a := range acoes {
			if err := s.executar(a); err != nil {
				return fmt.Errorf("%s: %w", curta(a), err)
			}
		}
		if acoes = s.planejar().Acoes; len(acoes) == 0 {
			return s.iguais()
		}
	}
	return fmt.Errorf("não estabilizou")
}

// Os nomes de conflito de qualquer usuário são válidos, cabem em 255 bytes e não repetem nada.
func TestNomeDeConflito(t *testing.T) {
	longo := strings.Repeat("ç", 125) + ".docx" // 255 bytes
	for _, c := range []struct{ usuario, nome, quer string }{
		{"Ana", "a.txt", "a (conflito de Ana 2026-12-11 1430).txt"},
		{"Ana", ".oculto", ".oculto (conflito de Ana 2026-12-11 1430)"},
		{`EMPRESA\ana:1?`, "a.b.txt", "a.b (conflito de EMPRESA_ana_1_ 2026-12-11 1430).txt"},
		{" ", "a", "a (conflito de este computador 2026-12-11 1430)"},
		{"\xff\n", "a", "a (conflito de __ 2026-12-11 1430)"},
		{strings.Repeat("é", 300), longo, ""},
		{"Ana", strings.Repeat("a", 100) + "." + strings.Repeat("b", 150), ""},
	} {
		op := opTeste
		op.Usuario = c.usuario
		destino := func(locais ...string) string {
			s := montar(nil, append(locais, c.nome+"=v1"), l{"1 " + c.nome + "=v2"}, nil)
			b, v, r := s.entrada()
			p := Decidir(b, v, r, op)
			i := slices.IndexFunc(p.Acoes, func(a modelo.Acao) bool { return a.Tipo == modelo.SepararConflito })
			if i < 0 {
				t.Fatalf("%q: sem conflito", c.nome)
			}
			return modelo.Nome(p.Acoes[i].Destino)
		}
		nome := destino()
		if c.quer != "" && nome != c.quer {
			t.Errorf("%q, quero %q", nome, c.quer)
		}
		if p := modelo.ProblemaNoNome(nome); p != "" {
			t.Errorf("%q: %s", nome, p)
		}
		// Com o nome já tomado, inclusive por quem só difere em maiúsculas, ganha um número.
		outro := destino(strings.ToUpper(nome) + "=v3")
		if modelo.Chave(outro) == modelo.Chave(nome) || modelo.ProblemaNoNome(outro) != "" {
			t.Errorf("%q colide ou é inválido", outro)
		}
	}
	// Tomado na nuvem, por outro item que nem veio para cá ainda.
	s := montar(nil, l{"a=v1"}, l{"1 a=v2", "2 A (Conflito de Ana 2026-12-11 1430)=v3"}, nil)
	if a := s.planejar().Acoes[0]; modelo.Nome(a.Destino) != "a (conflito de Ana 2026-12-11 1430 2)" {
		t.Errorf("%q", a.Destino)
	}
}

// grande monta 50 pastas, cada uma com uma subpasta e n/50 arquivos, em sincronia.
func grande(n int) ([]modelo.Base, modelo.Varredura, []modelo.Remoto) {
	s := novoSimulador()
	por := func(id, c string, conteudo string) {
		x := noSim{id: id, caminho: c, conteudo: conteudo, pasta: conteudo == ""}
		s.local[modelo.Chave(c)], s.nuvem[modelo.Chave(c)] = &x, &x
		s.base[id] = modelo.Base{ID: id, Caminho: c, Pasta: x.pasta, Etag: hashDe(&x), Tamanho: int64(len(conteudo))}
	}
	for p := range 50 {
		por(fmt.Sprintf("p%d", p), fmt.Sprintf("Empresa/Pasta %d", p), "")
		por(fmt.Sprintf("s%d", p), fmt.Sprintf("Empresa/Pasta %d/Sub", p), "")
	}
	for k := range n {
		por(fmt.Sprintf("a%d", k), fmt.Sprintf("Empresa/Pasta %d/Sub/arquivo %d.txt", k%50, k), fmt.Sprintf("conteúdo %d", k))
	}
	return s.entrada()
}

// Mover uma pasta cheia e renomear a subpasta no mesmo ciclo são duas ou três ações, e não uma por
// arquivo. Aqui só o conteúdo identifica: da pasta de cima, que só tinha a subpasta, nada resta.
func TestPastaGrandeMovida(t *testing.T) {
	base, v, remoto := grande(50000)
	primeiras := func(p modelo.Plano) (tem []string) {
		for _, a := range p.Acoes[:min(len(p.Acoes), 5)] {
			tem = append(tem, curta(a))
		}
		return tem
	}
	mover := func(c *string) {
		if modelo.Chave(*c) == "empresa/pasta 7" || modelo.Dentro(*c, "Empresa/Pasta 7") {
			*c = "Empresa/Pasta 8/Levada" + strings.TrimPrefix(*c, "Empresa/Pasta 7")
			*c = strings.Replace(*c, "Levada/Sub", "Levada/Outra", 1)
		}
	}
	daqui := v
	daqui.Itens = slices.Clone(v.Itens)
	for i := range daqui.Itens {
		mover(&daqui.Itens[i].Caminho)
	}
	quer := l{"criar-pasta-remota Pasta 8/Levada/", "mover-remoto Pasta 7/Sub/ > Pasta 8/Levada/Outra #s7", "excluir-remoto Pasta 7/ #p7"}
	if tem := primeiras(Decidir(base, daqui, remoto, opTeste)); !slices.Equal(tem, quer) {
		t.Errorf("aqui: %q", tem)
	}
	deLa := slices.Clone(remoto)
	for i := range deLa {
		mover(&deLa[i].Caminho)
	}
	quer = l{"mover-local Pasta 7/ > Pasta 8/Levada #p7", "mover-local Pasta 8/Levada/Sub/ > Pasta 8/Levada/Outra #s7"}
	if tem := primeiras(Decidir(base, v, deLa, opTeste)); !slices.Equal(tem, quer) {
		t.Errorf("na nuvem: %q", tem)
	}
}

// Renomear uma pasta cheia e criar outra com o nome antigo, ou trocar duas de nome.
func TestPastaGrandeTrocada(t *testing.T) {
	base, v, remoto := grande(50000)
	for _, c := range []struct {
		nome   string
		outra  string
		a, b   string
		maximo int
	}{
		{"recriada", "Empresa/Pasta 7/novo", "Empresa/Pasta 7", "Empresa/Pasta 7 antiga", 3},
		{"troca", "", "Empresa/Pasta 7", "Empresa/Pasta 8", 3},
	} {
		w := modelo.Varredura{Itens: slices.Clone(v.Itens)}
		for i := range w.Itens {
			x := &w.Itens[i]
			switch pasta, resto := x.Caminho+"/", ""; {
			case strings.HasPrefix(pasta, c.a+"/"):
				resto = x.Caminho[len(c.a):]
				x.Caminho = c.b + resto
			case strings.HasPrefix(pasta, c.b+"/"):
				x.Caminho = c.a + x.Caminho[len(c.b):]
			}
		}
		if c.outra != "" {
			w.Itens = append(w.Itens, modelo.Local{Caminho: c.a, Pasta: true}, modelo.Local{Caminho: c.outra, Hash: "h:n", Tamanho: 1})
		}
		if p := Decidir(base, w, remoto, opTeste); len(p.Acoes) > c.maximo {
			t.Errorf("%s: %d ações, a começar por %s", c.nome, len(p.Acoes), curta(p.Acoes[0]))
		}
	}
}

// Nomes longos que o corte deixa iguais não podem custar uma busca do zero cada um.
func TestMuitosNomesCortados(t *testing.T) {
	var v modelo.Varredura
	var remoto []modelo.Remoto
	const n = 10000
	for k := range n {
		c := fmt.Sprintf("Empresa/%s%05d.txt", strings.Repeat("0", 220), k)
		v.Itens = append(v.Itens, modelo.Local{Caminho: c, Hash: "h:a", Tamanho: 1})
		remoto = append(remoto, modelo.Remoto{ID: fmt.Sprint(k), Caminho: c, Etag: "h:b", Tamanho: 1})
	}
	inicio := time.Now()
	p := Decidir(nil, v, remoto, opTeste)
	// Já levou mais de 50 s. A folga é para máquinas lentas e para -race.
	if d := time.Since(inicio); d > 5*time.Second {
		t.Errorf("levou %v", d)
	}
	nomes := map[string]bool{}
	for _, a := range p.Acoes {
		if a.Tipo == modelo.SepararConflito {
			if x := modelo.ProblemaNoNome(modelo.Nome(a.Destino)); x != "" {
				t.Fatalf("%q: %s", a.Destino, x)
			}
			nomes[modelo.Chave(a.Destino)] = true
		}
	}
	if len(nomes) != n {
		t.Errorf("%d nomes diferentes", len(nomes))
	}
}

// Se a mudança de maiúsculas for pulada, o conteúdo não pode seguir na frente: a base diria que o
// nome já era o novo, e o ciclo seguinte desfaria o que a pessoa fez.
func TestMaiusculasPuladas(t *testing.T) {
	for _, c := range []struct{ local, nuvem string }{
		{"A=v2", "1 a=v1"}, {"a=v1", "1 A=v2"}, {"A=v1", "1 a=v2"}, {"a=v2", "1 A=v1"},
	} {
		s := montar(l{"1 a=v1"}, l{c.local}, l{c.nuvem}, nil)
		acoes := s.planejar().Acoes
		if len(acoes) != 2 || acoes[0].Destino == "" {
			t.Fatalf("%v", acoes)
		}
		if err := s.executar(acoes[1]); err == nil {
			t.Errorf("%+v: %s passou sem o movimento", c, curta(acoes[1]))
		}
		if err := s.terminar(nil); err != nil || s.local.em("Empresa/A").caminho != "Empresa/A" || s.nuvem.em("Empresa/A").conteudo != "v2" {
			t.Errorf("%+v: %v\n%v", c, err, s.local)
		}
	}
}

// No lugar da pasta P há outra, que era Q, com um incerto dentro. P parece excluída, mas o incerto
// pode ter vindo dela. (Semente 7027092 do simulador.)
func TestIncertoEmOutraPastaNoLugar(t *testing.T) {
	s := montar(l{"1 A", "2 A/P", "3 A/Q", "4 A/Q/x=v1", "5 A/Q/y=v2", "6 A/r=v3"}, l{"B", "B/P", "B/P/x=v1", "B/P/y=v2", "B/r=v3"},
		l{"1 A", "2 A/P", "3 Z", "4 Z/x=v1", "5 Z/y=v2", "6 A/r=v3"}, l{"B/P/c"})
	acoes := s.planejar().Acoes
	if len(acoes) != 1 || curta(acoes[0]) != "mover-remoto A/ > B #1" {
		t.Errorf("%v", acoes)
	}
	for _, a := range acoes {
		if err := s.executar(a); err != nil {
			t.Error(err)
		}
	}
	s.incertos = nil
	if err := s.terminar(nil); err != nil {
		t.Error(err)
	}
}

func TestPastaSincronizadaIlegivel(t *testing.T) {
	for _, c := range []string{"", ".", "Empresa"} {
		base, _, remoto := montar(l{"1 a=v1", "2 P", "3 P/b=v2"}, nil, l{"1 a=v1", "2 P", "3 P/b=v3"}, nil).entrada()
		if p := Decidir(base, modelo.Varredura{Incertos: []string{c}}, remoto, opTeste); len(p.Acoes) > 0 {
			t.Errorf("incerto %q: %v", c, p.Acoes)
		}
	}
}

func TestExclusoes(t *testing.T) {
	plano := func(n int) (p modelo.Plano) {
		for k := range n {
			p.Acoes = append(p.Acoes, modelo.Acao{Tipo: modelo.ExcluirLocal, ID: fmt.Sprint(k)})
		}
		return p
	}
	for _, c := range []struct {
		exclusoes, total int
		demais           bool
	}{
		{0, 0, false}, {1, 3, false}, {4, 4, false}, {5, 5, true}, {5, 25, false}, {5, 24, true},
		{20, 100, false}, {21, 100, true}, {50, 1000, false}, {51, 1000, true}, {51, 100000, true},
	} {
		if n, demais := Exclusoes(plano(c.exclusoes), c.total); n != c.exclusoes || demais != c.demais {
			t.Errorf("%d de %d: %d, %v", c.exclusoes, c.total, n, demais)
		}
	}
	// Cada item conta uma vez, pastas contam pelo que têm, e mover não é excluir.
	p := plano(3)
	p.Acoes = append(p.Acoes, p.Acoes[0], modelo.Acao{Tipo: modelo.ExcluirRemoto, ID: "x"}, modelo.Acao{Tipo: modelo.ExcluirRemoto, ID: "p", Pasta: true}, modelo.Acao{Tipo: modelo.MoverLocal, ID: "y"})
	if n, _ := Exclusoes(p, 100); n != 4 {
		t.Errorf("contou %d", n)
	}
}

// Esquecer da base o que TrazerDeVolta indica restaura tudo, dos dois lados, sem conflito e sem
// desfazer as outras mudanças.
func TestTrazerDeVolta(t *testing.T) {
	s := montar(
		l{"1 P", "2 P/a=v1", "3 P/Q", "4 P/Q/b=v2", "5 R", "6 R/c=v3", "7 d=v4", "8 e=v5", "9 vazia"},
		l{"R", "R/c=v3", "d=v4", "e=novo"},
		l{"1 P", "2 P/a=v1", "3 P/Q", "4 P/Q/b=v2", "7 d=v4", "8 e=v5", "9 vazia"}, nil)
	if n, _ := Exclusoes(s.planejar(), 5); n != 3 {
		t.Fatalf("%d exclusões", n)
	}
	base, v, remoto := s.entrada()
	ids := TrazerDeVolta(base, v, remoto, opTeste)
	slices.Sort(ids)
	if !slices.Equal(ids, l{"1", "2", "3", "4", "5", "6", "9"}) {
		t.Fatalf("esquecer %q", ids)
	}
	for _, id := range ids {
		delete(s.base, id)
	}
	if err := s.terminar(s.planejar().Acoes); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"P/a", "P/Q/b", "R/c", "vazia", "d", "e"} {
		if s.local.em("Empresa/"+c) == nil || s.nuvem.em("Empresa/"+c) == nil {
			t.Errorf("%s não voltou", c)
		}
	}
	if len(s.lixeira)+len(s.lixeiraLocal) > 0 || len(s.local) != 9 {
		t.Errorf("sobrou ou faltou algo:\n%v", s.local)
	}
}

// Esquecido da base, o arquivo a trazer de volta não pode ser tomado por outro de mesmo conteúdo.
func TestTrazerDeVoltaCopias(t *testing.T) {
	for _, c := range []struct {
		nome               string
		base, local, nuvem l
		quer               map[string]string
	}{
		{"cópia editada na nuvem", l{"1 A", "2 B", "3 A/f=v", "4 B/f=v"}, l{"A", "B", "A/f=v"}, l{"1 A", "2 B", "4 B/f=v4"},
			map[string]string{"A/f": "v", "B/f": "v4"}},
		{"outro item no lugar dela na nuvem", l{"1 a=v", "2 b=v"}, l{"a=v2"}, l{"2 a=v"}, nil},
	} {
		s := montar(c.base, c.local, c.nuvem, nil)
		base, v, remoto := s.entrada()
		var pedidos []string
		for _, a := range s.planejar().Acoes {
			if exclui(a) {
				pedidos = append(pedidos, strings.TrimPrefix(a.Hash+a.Etag, "h:"))
			}
		}
		for _, id := range TrazerDeVolta(base, v, remoto, opTeste) {
			delete(s.base, id)
		}
		if err := s.terminar(nil); err != nil {
			t.Errorf("%s: %v", c.nome, err)
		}
		for _, x := range pedidos {
			if !s.conteudos()[x] {
				t.Errorf("%s: %q não voltou\n%v", c.nome, x, s.local)
			}
		}
		for k, x := range c.quer {
			if n := s.local.em("Empresa/" + k); n == nil || n.conteudo != x {
				t.Errorf("%s: %s devia ter %q\n%v", c.nome, k, x, s.local)
			}
		}
	}
}

// 50 mil itens: parado, tudo novo, tudo excluído e tudo movido um a um.
func BenchmarkDecidir(b *testing.B) {
	base, v, remoto := grande(50000)
	movidos := modelo.Varredura{Itens: slices.Clone(v.Itens)}
	for i := range movidos.Itens {
		if m := &movidos.Itens[i]; !m.Pasta {
			m.Caminho = "Empresa/Pasta 1/" + modelo.Nome(m.Caminho) + " x"
		}
	}
	for _, c := range []struct {
		nome   string
		base   []modelo.Base
		local  modelo.Varredura
		remoto []modelo.Remoto
	}{
		{"parado", base, v, remoto}, {"primeira", nil, v, remoto}, {"baixar", nil, modelo.Varredura{}, remoto},
		{"excluido", base, modelo.Varredura{}, remoto}, {"movidos", base, movidos, remoto},
	} {
		b.Run(c.nome, func(b *testing.B) {
			for b.Loop() {
				Decidir(c.base, c.local, c.remoto, opTeste)
			}
		})
	}
}
