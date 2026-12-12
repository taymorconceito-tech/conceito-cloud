package bandeja

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
)

// figura é o desenho do ícone. Cada uma tem contorno ou sinal próprio: a cor é sempre a da marca,
// e ninguém precisa distinguir cores para saber o estado.
type figura int

const (
	figuraOk figura = iota
	figuraSincronizando
	figuraPausado
	figuraSemConexao
	figuraAtencao
	totalFiguras
)

var (
	corMarca = color.NRGBA{0x0d, 0x55, 0x60, 0xff}
	corClara = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

var tamanhosDoICO = []int{16, 20, 24, 32, 48}

// camada pinta de cor onde dentro é verdadeiro. As coordenadas são sempre as de um quadro 16 × 16,
// para o menor tamanho, o mais usado, cair em pixels inteiros.
type camada struct {
	dentro func(x, y float64) bool
	cor    color.NRGBA
}

// camadas vai de trás para a frente. A borda clara em volta é o que separa o desenho de uma barra
// de tarefas escura; numa barra clara, quem aparece é a cor da marca.
func (f figura) camadas() []camada {
	switch f {
	case figuraSincronizando:
		return []camada{
			{disco(8, 8, 8), corClara}, {disco(8, 8, 7), corMarca},
			// Duas setas em sentidos opostos.
			{uniao(
				retangulo(4, 5, 9, 7), poligono(8.5, 3, 12.6, 6, 8.5, 9),
			), corClara},
			{uniao(
				retangulo(7, 9, 12, 11), poligono(7.5, 7, 3.4, 10, 7.5, 13),
			), corClara},
		}
	case figuraPausado:
		return []camada{
			{cantosRedondos(0, 0, 16, 16, 4), corClara}, {cantosRedondos(1, 1, 15, 15, 3), corMarca},
			{uniao(retangulo(4, 4, 7, 12), retangulo(9, 4, 12, 12)), corClara},
		}
	case figuraSemConexao:
		// O único vazado: anel com um traço, como um sinal de proibido.
		return []camada{
			{disco(8, 8, 8), corClara}, {disco(8, 8, 7), corMarca}, {disco(8, 8, 4.7), corClara},
			{traco(4.2, 4.2, 11.8, 11.8, 1.2), corMarca},
		}
	case figuraAtencao:
		return []camada{
			{uniao(poligono(8, 1.2, 14.8, 14.8, 1.2, 14.8), traco(8, 1.2, 14.8, 14.8, 1.2), traco(14.8, 14.8, 1.2, 14.8, 1.2), traco(1.2, 14.8, 8, 1.2, 1.2)), corClara},
			{poligono(8, 1.4, 14.6, 14.7, 1.4, 14.7), corMarca},
			{uniao(retangulo(7, 5, 9, 10), retangulo(7, 11, 9, 13)), corClara},
		}
	}
	return []camada{
		{disco(8, 8, 8), corClara}, {disco(8, 8, 7), corMarca},
		{uniao(traco(4.5, 8.3, 7, 10.8, 1.1), traco(7, 10.8, 11.6, 5.6, 1.1)), corClara},
	}
}

func disco(cx, cy, r float64) func(x, y float64) bool {
	return func(x, y float64) bool { return math.Hypot(x-cx, y-cy) <= r }
}

func retangulo(x0, y0, x1, y1 float64) func(x, y float64) bool {
	return func(x, y float64) bool { return x >= x0 && x < x1 && y >= y0 && y < y1 }
}

func cantosRedondos(x0, y0, x1, y1, r float64) func(x, y float64) bool {
	return func(x, y float64) bool {
		dx := math.Max(0, math.Max(x0+r-x, x-(x1-r)))
		dy := math.Max(0, math.Max(y0+r-y, y-(y1-r)))
		return math.Hypot(dx, dy) <= r
	}
}

// traco é um segmento de ponta redonda; r é metade da espessura.
func traco(x0, y0, x1, y1, r float64) func(x, y float64) bool {
	dx, dy := x1-x0, y1-y0
	return func(x, y float64) bool {
		t := ((x-x0)*dx + (y-y0)*dy) / (dx*dx + dy*dy)
		t = math.Max(0, math.Min(1, t))
		return math.Hypot(x-x0-t*dx, y-y0-t*dy) <= r
	}
}

// poligono convexo, com os pontos em qualquer sentido.
func poligono(p ...float64) func(x, y float64) bool {
	return func(x, y float64) bool {
		var pos, neg bool
		for i := 0; i < len(p); i += 2 {
			j := (i + 2) % len(p)
			c := (p[j]-p[i])*(y-p[i+1]) - (p[j+1]-p[i+1])*(x-p[i])
			pos, neg = pos || c > 0, neg || c < 0
		}
		return !pos || !neg
	}
}

func uniao(fs ...func(x, y float64) bool) func(x, y float64) bool {
	return func(x, y float64) bool {
		for _, f := range fs {
			if f(x, y) {
				return true
			}
		}
		return false
	}
}

// desenhar faz a média de 8 × 8 amostras por pixel, para as bordas saírem suaves.
func desenhar(f figura, lado int) *image.NRGBA {
	const n = 8
	camadas := f.camadas()
	img := image.NewNRGBA(image.Rect(0, 0, lado, lado))
	escala := 16 / float64(lado)
	for py := range lado {
		for px := range lado {
			var r, g, b, cobertos int
			for i := range n * n {
				x := (float64(px) + (float64(i%n)+0.5)/n) * escala
				y := (float64(py) + (float64(i/n)+0.5)/n) * escala
				for c := len(camadas) - 1; c >= 0; c-- {
					if camadas[c].dentro(x, y) {
						cor := camadas[c].cor
						r, g, b, cobertos = r+int(cor.R), g+int(cor.G), b+int(cor.B), cobertos+1
						break
					}
				}
			}
			if cobertos > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r / cobertos), uint8(g / cobertos), uint8(b / cobertos), uint8(cobertos * 255 / (n * n))})
			}
		}
	}
	return img
}

func emPNG(f figura, lado int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, desenhar(f, lado)) // bytes.Buffer não falha, e o tamanho é válido
	return b.Bytes()
}

// Icone é o desenho do programa, em .ico, para os atalhos.
func Icone() []byte { return emICO(figuraOk, append(slices.Clone(tamanhosDoICO), 64, 256)...) }

// emICO junta os tamanhos num .ico com PNG dentro, aceito pelo Windows desde o Vista.
func emICO(f figura, tamanhos ...int) []byte {
	le := binary.LittleEndian
	n := len(tamanhos)
	cabeca := le.AppendUint16(nil, 0)
	cabeca = le.AppendUint16(cabeca, 1) // tipo: ícone
	cabeca = le.AppendUint16(cabeca, uint16(n))
	var corpo []byte
	for _, lado := range tamanhos {
		p := emPNG(f, lado)
		cabeca = append(cabeca, byte(lado), byte(lado), 0, 0) // 256 vira 0, como o formato pede
		cabeca = le.AppendUint16(cabeca, 1)                   // planos
		cabeca = le.AppendUint16(cabeca, 32)                  // bits por pixel
		cabeca = le.AppendUint32(cabeca, uint32(len(p)))
		cabeca = le.AppendUint32(cabeca, uint32(6+16*n+len(corpo)))
		corpo = append(corpo, p...)
	}
	return append(cabeca, corpo...)
}
