// Gera o arquivo de recursos que o compilador junta ao programa do Windows: só o ícone.
// Uso: go run ./cmd/gerar-recursos cmd/conceito-sync/recursos_windows_amd64.syso
package main

import (
	"encoding/binary"
	"log"
	"os"

	"conceito-cloud/sync/internal/bandeja"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("informe o arquivo de saída")
	}
	if err := os.WriteFile(os.Args[1], objeto(bandeja.Icone()), 0o644); err != nil {
		log.Fatal(err)
	}
}

const (
	tipoIcone = 3  // RT_ICON
	tipoGrupo = 14 // RT_GROUP_ICON
	semIdioma = 0
)

var le = binary.LittleEndian

type recurso struct {
	tipo, id uint32
	dados    []byte
}

// recursosDoIcone separa o .ico em imagens e num grupo que aponta para elas pelo número.
func recursosDoIcone(ico []byte) []recurso {
	n := int(le.Uint16(ico[4:]))
	grupo := append([]byte{}, ico[:6]...)
	var r []recurso
	for i := range n {
		e := ico[6+16*i:][:16]
		tam, onde := le.Uint32(e[8:]), le.Uint32(e[12:])
		id := uint32(i + 1)
		r = append(r, recurso{tipoIcone, id, ico[onde : onde+tam]})
		grupo = le.AppendUint16(append(grupo, e[:12]...), uint16(id))
	}
	return append(r, recurso{tipoGrupo, 1, grupo})
}

// objeto monta um COFF com uma seção .rsrc: três níveis de diretório (tipo, número, idioma), as
// descrições e os dados. O endereço de cada dado é acertado pelo ligador, pelas relocações.
func objeto(ico []byte) []byte {
	const dir, entrada, descricao, pasta = 16, 8, 16, 1 << 31
	r := recursosDoIcone(ico)
	icones := len(r) - 1
	inicioIcones := dir + 2*entrada
	inicioGrupo := inicioIcones + dir + icones*entrada
	inicioIdiomas := inicioGrupo + dir + entrada
	inicioDescricoes := inicioIdiomas + len(r)*(dir+entrada)
	inicioDados := inicioDescricoes + len(r)*descricao

	var s []byte
	u32 := func(vs ...int) {
		for _, v := range vs {
			s = le.AppendUint32(s, uint32(v))
		}
	}
	cabecalho := func(n int) {
		u32(0, 0, 0)
		s = le.AppendUint16(le.AppendUint16(s, 0), uint16(n)) // só entradas por número
	}
	cabecalho(2)
	u32(tipoIcone, pasta|inicioIcones, tipoGrupo, pasta|inicioGrupo)
	for _, grupo := range [][]recurso{r[:icones], r[icones:]} {
		cabecalho(len(grupo))
		for i, x := range grupo {
			if x.tipo == tipoGrupo {
				i = icones
			}
			u32(int(x.id), pasta|(inicioIdiomas+i*(dir+entrada)))
		}
	}
	for i := range r {
		cabecalho(1)
		u32(semIdioma, inicioDescricoes+i*descricao)
	}
	onde := inicioDados
	var relocacoes []byte
	for i, x := range r {
		relocacoes = le.AppendUint32(relocacoes, uint32(inicioDescricoes+i*descricao))
		relocacoes = le.AppendUint32(relocacoes, 0)      // símbolo: o da seção
		relocacoes = le.AppendUint16(relocacoes, 0x0003) // IMAGE_REL_AMD64_ADDR32NB
		u32(onde, len(x.dados), 0, 0)
		onde += (len(x.dados) + 7) &^ 7
	}
	for _, x := range r {
		s = append(s, x.dados...)
		s = append(s, make([]byte, -len(x.dados)&7)...)
	}

	const inicioDaSecao = 20 + 40
	var o []byte
	p32 := func(v int) { o = le.AppendUint32(o, uint32(v)) }
	p16 := func(v int) { o = le.AppendUint16(o, uint16(v)) }
	p16(0x8664) // amd64
	p16(1)      // seções
	p32(0)
	p32(inicioDaSecao + len(s) + len(relocacoes)) // tabela de símbolos
	p32(1)
	p16(0)
	p16(0)
	o = append(o, ".rsrc\x00\x00\x00"...)
	p32(0)
	p32(0)
	p32(len(s))
	p32(inicioDaSecao)
	p32(inicioDaSecao + len(s))
	p32(0)
	p16(len(r))
	p16(0)
	p32(0x40000040) // dados já preenchidos, só leitura
	o = append(append(o, s...), relocacoes...)
	o = append(o, ".rsrc\x00\x00\x00"...)
	p32(0)
	p16(1)
	p16(0)
	o = append(o, 3, 0) // símbolo estático
	p32(4)              // tabela de textos vazia: só o próprio tamanho
	return o
}
