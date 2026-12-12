package estado

import (
	"errors"
	"slices"
	"testing"
)

// O servidor registra "delete" e depois "create" ou "restore" da pasta, sem uma linha para o que há
// dentro. Esse conteúdo continua existindo na nuvem.
func TestPastaQueVoltaNaoPareceVazia(t *testing.T) {
	e, _ := abrir(t)
	certo(t, e.SubstituirEspacos([]Espaco{{"e", "Empresa", ""}, {"p", "Pessoal", ""}}))
	certo(t, errors.Join(e.SubstituirArvore("p", nil), e.SubstituirArvore("e", []ItemRemoto{r("0", "e", "", "P", true), r("1", "e", "0", "f.txt", false)})))
	for _, espaco := range []string{"e", "p"} {
		certo(t, e.Transacao(func(tx Tx) error {
			return errors.Join(tx.RemoverRemoto("0"), tx.GravarRemoto(r("0", espaco, "", "P", true)), tx.GravarPosicao(7))
		}))
		itens, err := e.Remotos()
		quer(t, err, ErrArvoreRemota)
		if itens != nil {
			t.Error("devolveu parte da árvore")
		}
		certo(t, e.SubstituirConteudo("0", []ItemRemoto{r("1", espaco, "0", "f.txt", false)}))
		nome := map[string]string{"e": "Empresa", "p": "Pessoal"}[espaco]
		conferirRemotos(t, e.operacoes, "0="+nome+"/P", "1="+nome+"/P/f.txt")
	}
}

func TestEspacoNaoListadoNaoPareceVazio(t *testing.T) {
	e, _ := abrir(t)
	espaco := []Espaco{{"e", "Empresa", ""}}
	certo(t, errors.Join(e.SubstituirEspacos(espaco), e.SubstituirArvore("e", []ItemRemoto{r("1", "e", "", "a.txt", false)}), e.GravarPosicao(5)))
	certo(t, errors.Join(e.SubstituirEspacos(nil), e.SubstituirEspacos(espaco)))
	_, err := e.Remotos()
	quer(t, err, ErrArvoreRemota)
	certo(t, e.SubstituirArvore("e", nil)) // listado, e vazio mesmo
	certo(t, e.SubstituirEspacos(espaco))  // repetir não esquece que já foi listado
	conferirRemotos(t, e.operacoes)
	quer(t, e.SubstituirArvore("outro", nil), ErrArvoreRemota)
}

// Pares que a nuvem aceita e modelo.Chave confunde: listar de novo traria os mesmos dois.
func TestNomesQueSoANuvemDistingue(t *testing.T) {
	e, _ := abrir(t)
	certo(t, errors.Join(e.SubstituirEspacos([]Espaco{{"e", "Empresa", ""}}), e.SubstituirArvore("e", []ItemRemoto{
		r("1", "e", "", "İ.txt", false), r("2", "e", "", "i.txt", false),
		r("3", "e", "", "ΟΔΟΣ", true), r("4", "e", "", "οδοσ", true),
		r("5", "e", "3", "x", false), r("6", "e", "4", "x", false),
	})))
	conferirRemotos(t, e.operacoes, "2=Empresa/i.txt", "1=Empresa/İ.txt",
		"3=Empresa/ΟΔΟΣ", "5=Empresa/ΟΔΟΣ/x", "4=Empresa/οδοσ", "6=Empresa/οδοσ/x")
}

func conferirPorListar(t *testing.T, o operacoes, quer ...string) {
	t.Helper()
	espacos, pastas, err := o.PorListar()
	certo(t, err)
	var veio []string
	for _, e := range espacos {
		veio = append(veio, "espaço "+e.ID)
	}
	for _, p := range pastas {
		veio = append(veio, p.ID)
	}
	if !slices.Equal(veio, quer) {
		t.Errorf("por listar: veio %q; queria %q", veio, quer)
	}
}

func TestPorListar(t *testing.T) {
	e, caminho := abrir(t)
	certo(t, e.SubstituirEspacos([]Espaco{{"e", "Empresa", ""}, {"p", "Pessoal", ""}}))
	conferirPorListar(t, e.operacoes, "espaço e", "espaço p")
	certo(t, errors.Join(e.SubstituirArvore("p", nil), e.SubstituirArvore("e", []ItemRemoto{
		r("A", "e", "", "A", true), r("B", "e", "A", "B", true), r("b", "e", "B", "b", false), r("x", "e", "", "x", false)})))
	conferirPorListar(t, e.operacoes)

	// Conhecida que muda de nome, de lugar e de espaço não precisa ser listada.
	certo(t, errors.Join(e.GravarRemoto(r("B", "e", "", "B2", true)), e.GravarRemoto(r("A", "p", "", "A", true))))
	conferirPorListar(t, e.operacoes)
	// Arquivo que vira pasta, sim; e reabrir não esquece.
	certo(t, errors.Join(e.GravarRemoto(r("x", "e", "", "x", true)), e.GravarRemoto(r("N", "e", "x", "N", true)),
		e.GravarRemoto(r("N", "e", "x", "N2", true)), e.Fechar()))
	e = reabrir(t, caminho)
	conferirPorListar(t, e.operacoes, "N", "x")

	// O que não é da pasta, ou uma pasta desconhecida, não passa, e nada muda.
	for pasta, itens := range map[string][]ItemRemoto{"x": {r("y", "e", "A", "y", false)}, "N": {r("N", "e", "N", "N", true)}, "b": nil, "?": nil, "": nil} {
		quer(t, e.SubstituirConteudo(pasta, itens), ErrArvoreRemota)
	}
	// Nem trazer para dentro a pasta onde ela mesma está.
	quer(t, e.SubstituirConteudo("N", []ItemRemoto{r("x", "e", "N", "x", true)}), ErrArvoreRemota)
	conferirPorListar(t, e.operacoes, "N", "x")

	// A listagem vale para as pastas de dentro. B veio de outro lugar, já sem o que tinha.
	certo(t, e.SubstituirConteudo("x", []ItemRemoto{r("n", "e", "N", "n", false), r("N", "e", "x", "N", true), r("B", "e", "x", "B", true)}))
	conferirPorListar(t, e.operacoes)
	conferirRemotos(t, e.operacoes, "x=Empresa/x", "B=Empresa/x/B", "N=Empresa/x/N", "n=Empresa/x/N/n", "A=Pessoal/A")
	certo(t, e.SubstituirConteudo("x", nil))
	conferirRemotos(t, e.operacoes, "x=Empresa/x", "A=Pessoal/A")
}
