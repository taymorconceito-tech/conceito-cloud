package bandeja

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

func TestICO(t *testing.T) {
	for f := range totalFiguras {
		ico := emICO(f, tamanhosDoICO...)
		le := binary.LittleEndian
		if le.Uint16(ico[2:]) != 1 || int(le.Uint16(ico[4:])) != len(tamanhosDoICO) {
			t.Fatalf("figura %d: cabeçalho errado", f)
		}
		fim := 6 + 16*len(tamanhosDoICO)
		for i, lado := range tamanhosDoICO {
			e := ico[6+16*i:]
			tam, onde := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
			if int(e[0]) != lado || int(e[1]) != lado || onde != fim {
				t.Fatalf("figura %d, %d px: entrada errada", f, lado)
			}
			img, err := png.Decode(bytes.NewReader(ico[onde : onde+tam]))
			if err != nil || img.Bounds().Dx() != lado || img.Bounds().Dy() != lado {
				t.Fatalf("figura %d, %d px: %v", f, lado, err)
			}
			fim = onde + tam
		}
		if fim != len(ico) {
			t.Errorf("figura %d: sobraram bytes", f)
		}
	}
}

// sobre devolve a luminosidade de cada pixel do ícone em cima de um fundo.
func sobre(img image.Image, fundo color.Color) []int {
	tela := image.NewNRGBA(img.Bounds())
	draw.Draw(tela, tela.Bounds(), image.NewUniform(fundo), image.Point{}, draw.Src)
	draw.Draw(tela, tela.Bounds(), img, image.Point{}, draw.Over)
	var l []int
	for i := 0; i < len(tela.Pix); i += 4 {
		l = append(l, (299*int(tela.Pix[i])+587*int(tela.Pix[i+1])+114*int(tela.Pix[i+2]))/1000)
	}
	return l
}

var fundos = []color.Color{color.NRGBA{0xee, 0xf2, 0xf5, 0xff}, color.NRGBA{0x1c, 0x1c, 0x1c, 0xff}}

// Em 16 px, em barra clara ou escura, cada ícone aparece e nenhum se confunde com outro mesmo sem
// cor nenhuma.
func TestIconesSeDistinguemSemCor(t *testing.T) {
	for _, fundo := range fundos {
		vazio := sobre(image.NewNRGBA(image.Rect(0, 0, 16, 16)), fundo)
		diferentes := func(a, b []int) (n int) {
			for i := range a {
				if d := a[i] - b[i]; d > 60 || d < -60 {
					n++
				}
			}
			return n
		}
		for a := range totalFiguras {
			la := sobre(desenhar(a, 16), fundo)
			if n := diferentes(la, vazio); n < 40 {
				t.Errorf("figura %d some no fundo %v: só %d pixels", a, fundo, n)
			}
			for b := a + 1; b < totalFiguras; b++ {
				if n := diferentes(la, sobre(desenhar(b, 16), fundo)); n < 25 {
					t.Errorf("figuras %d e %d parecidas no fundo %v: %d pixels", a, b, fundo, n)
				}
			}
		}
	}
}

// TestAmostra só grava a folha para conferir no olho, quando CONCEITO_AMOSTRA diz onde.
func TestAmostra(t *testing.T) {
	destino := os.Getenv("CONCEITO_AMOSTRA")
	if destino == "" {
		t.Skip("defina CONCEITO_AMOSTRA com o arquivo PNG de saída")
	}
	ampliar := func(img *image.NRGBA, v int) *image.NRGBA {
		g := image.NewNRGBA(image.Rect(0, 0, img.Rect.Dx()*v, img.Rect.Dy()*v))
		for y := range g.Rect.Dy() {
			for x := range g.Rect.Dx() {
				g.SetNRGBA(x, y, img.NRGBAAt(x/v, y/v))
			}
		}
		return g
	}
	const linha, meia = 112, 620
	folha := image.NewNRGBA(image.Rect(0, 0, 2*meia, linha*int(totalFiguras)))
	for lado, fundo := range fundos {
		draw.Draw(folha, image.Rect(lado*meia, 0, (lado+1)*meia, folha.Rect.Dy()), image.NewUniform(fundo), image.Point{}, draw.Src)
		for f := range totalFiguras {
			x, y := lado*meia+8, int(f)*linha+8
			por := func(img *image.NRGBA) {
				draw.Draw(folha, img.Rect.Add(image.Pt(x, y)), img, image.Point{}, draw.Over)
				x += img.Rect.Dx() + 10
			}
			for _, t := range tamanhosDoICO {
				por(desenhar(f, t))
			}
			por(ampliar(desenhar(f, 16), 6))
			por(ampliar(desenhar(f, 24), 4))
			por(ampliar(desenhar(f, 48), 2))
		}
	}
	arq, err := os.Create(destino)
	if err != nil {
		t.Fatal(err)
	}
	defer arq.Close()
	if err := png.Encode(arq, folha); err != nil {
		t.Fatal(err)
	}
}
