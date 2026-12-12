// Package varredura lê a pasta do computador e monta a árvore local (ADR 0006). Só lê: a única
// escrita é a marca da raiz. O que não puder ser lido com certeza vira "incerto", nunca ausência.
package varredura

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"conceito-cloud/sync/internal/modelo"
)

// repouso é quanto um arquivo precisa estar parado para ser lido. Além de esperar quem ainda está
// gravando, garante que uma gravação depois do hash tenha outro mtime, mesmo em discos que só
// marcam de 2 em 2 segundos (FAT): tamanho e mtime iguais aos da base valem como conteúdo igual.
const repouso = 2 * time.Second

var errMudando = errors.New("o arquivo está mudando")

// pastaLida guarda a data que a pasta tinha logo antes de ser listada.
type pastaLida struct {
	caminho modelo.Caminho
	mtime   time.Time
}

type varredor struct {
	ctx  context.Context
	raiz string
	base map[string]modelo.Base
	// vistos e incertos são por modelo.Chave.
	vistos, incertos map[string]bool
	v                modelo.Varredura
	lidas            []pastaLida
	// aoLer é chamado durante o hash. Só nos testes.
	aoLer func(caminho string)
}

// Varrer devolve a árvore local de raiz/<espaço>, para cada espaço, em ordem determinística. Com
// erro, o resultado não serve. ErrRaizSumiu e ErrEspacoSumiu dizem que a pasta não está lá.
//
// O hash da base é reaproveitado quando tipo, tamanho e mtime são os mesmos.
//
// Além do que existe e não deu para ler, vão para Incertos: o que some durante a varredura (pode
// ser um programa trocando o arquivo; a próxima confirma), o que faltou da base se alguma pasta
// mudou depois de lida (pode ter ido para lá), o segundo de dois nomes que só diferem
// em maiúsculas (o caminho cobre os dois) e os espaços da base que não foram pedidos.
func Varrer(ctx context.Context, raiz, identidade string, espacos []string, base []modelo.Base) (modelo.Varredura, error) {
	return varrer(ctx, raiz, identidade, espacos, base, nil)
}

func varrer(ctx context.Context, raiz, identidade string, espacos []string, base []modelo.Base, aoLer func(string)) (modelo.Varredura, error) {
	nada := modelo.Varredura{}
	if err := conferirEspacos(espacos); err != nil {
		return nada, err
	}
	// Com caminho absoluto, o pacote "os" aceita mais de 260 caracteres no Windows: ele mesmo põe o
	// prefixo \\?\. abrirParaLer faz o mesmo por conta própria.
	raiz, err := filepath.Abs(raiz)
	if err != nil {
		return nada, err
	}
	if err := ConferirRaiz(raiz, identidade, espacos); err != nil {
		return nada, err
	}
	a := &varredor{
		ctx: ctx, raiz: raiz, aoLer: aoLer,
		base:     make(map[string]modelo.Base, len(base)),
		vistos:   make(map[string]bool, len(base)),
		incertos: map[string]bool{},
	}
	for _, b := range base {
		a.base[modelo.Chave(b.Caminho)] = b
	}
	for _, e := range espacos {
		if err := a.pasta(e); err != nil {
			return nada, err
		}
	}
	if err := a.conferirAusentes(espacos, base); err != nil {
		return nada, err
	}
	// De novo no fim: se o disco saiu no meio, o que faltou não foi excluído.
	if err := ConferirRaiz(raiz, identidade, espacos); err != nil {
		return nada, err
	}
	slices.Sort(a.v.Incertos)
	return a.v, nil
}

func (a *varredor) incerto(c modelo.Caminho) {
	a.incertos[modelo.Chave(c)] = true
	a.v.Incertos = append(a.v.Incertos, c)
}

func (a *varredor) avisar(c modelo.Caminho, motivo string) {
	a.incerto(c)
	a.v.Avisos = append(a.v.Avisos, modelo.Aviso{Caminho: c, Motivo: motivo})
}

// falhou trata o que existe e não pôde ser lido. Bloqueado ou sumido é passageiro e não merece
// aviso; o resto a pessoa precisa saber.
func (a *varredor) falhou(c modelo.Caminho, err error) {
	if Passageiro(err) {
		a.incerto(c)
		return
	}
	a.avisar(c, fmt.Sprintf("não consegui ler: %v", err))
}

func (a *varredor) noDisco(c modelo.Caminho) string {
	return filepath.Join(a.raiz, filepath.FromSlash(c))
}

// pasta percorre o conteúdo de c. Só devolve erro se a varredura inteira deve parar.
func (a *varredor) pasta(c modelo.Caminho) error {
	if err := a.ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(a.noDisco(c))
	if err != nil {
		a.falhou(c, err)
		return nil
	}
	a.lidas = append(a.lidas, pastaLida{c, info.ModTime()})
	entradas, err := os.ReadDir(a.noDisco(c)) // em ordem de nome
	if err != nil {
		// Uma lista parcial não serve: o que faltasse pareceria excluído.
		a.falhou(c, err)
		return nil
	}
	for _, e := range entradas {
		if err := a.ctx.Err(); err != nil {
			return err
		}
		if err := a.entrada(c+"/"+e.Name(), e.Name()); err != nil {
			return err
		}
	}
	return nil
}

func (a *varredor) entrada(c modelo.Caminho, nome string) error {
	if modelo.Ignorado(nome) {
		return nil
	}
	if p := modelo.ProblemaNoNome(nome); p != "" {
		a.avisar(c, p)
		return nil
	}
	// A nuvem guarda nomes em NFC. Um nome com acento separado da letra (vindo de um Mac, em geral)
	// voltaria de lá com outra grafia e pareceria outro arquivo.
	if strings.ContainsFunc(nome, func(r rune) bool { return r >= 0x300 && r <= 0x36f }) {
		a.avisar(c, "o nome tem acentos separados das letras; renomeie digitando o nome de novo")
		return nil
	}
	chave := modelo.Chave(c)
	if a.vistos[chave] {
		a.avisar(c, "há outro item com o mesmo nome, só com maiúsculas diferentes")
		return nil
	}
	a.vistos[chave] = true

	// Lstat, e não os dados da listagem: no Windows estes ficam atrasados enquanto o arquivo está
	// aberto, ou se ele foi gravado por outro link.
	info, err := os.Lstat(a.noDisco(c))
	if err != nil {
		a.falhou(c, err)
		return nil
	}
	item := modelo.Local{Caminho: c, Mtime: info.ModTime()}
	switch {
	case ehPasta(info):
		item.Pasta = true
		a.v.Itens = append(a.v.Itens, item)
		return a.pasta(c)
	case !info.Mode().IsRegular():
		a.avisar(c, "é um atalho de sistema (link ou junção) ou um arquivo especial, que não é sincronizado")
		return nil
	}
	item.Tamanho = info.Size()
	if recente(info) {
		a.incerto(c)
		return nil
	}
	if b, ok := a.base[chave]; ok && !b.Pasta && b.Etag != "" && b.Tamanho == item.Tamanho && b.Mtime.Equal(item.Mtime) {
		item.Hash = b.Etag
	} else if soNaNuvem(info) {
		a.avisar(c, "o conteúdo está só em outro serviço de nuvem (OneDrive, por exemplo), e não neste computador")
		return nil
	} else if item.Hash, err = a.hash(c, info); err != nil {
		if a.ctx.Err() != nil {
			return a.ctx.Err()
		}
		a.falhou(c, err)
		return nil
	}
	a.v.Itens = append(a.v.Itens, item)
	return nil
}

func recente(info fs.FileInfo) bool { return time.Since(info.ModTime()).Abs() < repouso }

// ehPasta não vale para links nem para pontos de nova análise.
func ehPasta(info fs.FileInfo) bool { return info.Mode().Type() == fs.ModeDir }

func iguais(a, b fs.FileInfo) bool {
	return b.Mode().IsRegular() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// hash calcula o sha256 e confere que o arquivo do caminho foi o mesmo do começo ao fim.
func (a *varredor) hash(c modelo.Caminho, antes fs.FileInfo) (string, error) {
	caminho := a.noDisco(c)
	f, err := abrirParaLer(caminho)
	if err != nil {
		return "", err
	}
	defer f.Close()
	aberto, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !iguais(antes, aberto) {
		return "", errMudando
	}
	resumo := sha256.New()
	lidos, err := io.Copy(resumo, leitorComCtx{a, caminho, f})
	if err != nil {
		return "", err
	}
	depois, err := f.Stat()
	if err != nil {
		return "", err
	}
	// O caminho também: um programa pode ter trocado o arquivo por outro, e o aberto é o antigo.
	agora, err := os.Lstat(caminho)
	if err != nil {
		return "", err
	}
	if lidos != antes.Size() || !iguais(antes, depois) || !iguais(antes, agora) || !os.SameFile(aberto, agora) {
		return "", errMudando
	}
	return hex.EncodeToString(resumo.Sum(nil)), nil
}

// leitorComCtx deixa cancelar no meio de um arquivo grande.
type leitorComCtx struct {
	a       *varredor
	caminho string
	f       *os.File
}

func (l leitorComCtx) Read(p []byte) (int, error) {
	if err := l.a.ctx.Err(); err != nil {
		return 0, err
	}
	if l.a.aoLer != nil {
		l.a.aoLer(l.caminho)
	}
	return l.f.Read(p)
}

// conferirAusentes olha de novo cada item da base que não apareceu. Muitos programas salvam
// apagando e recriando, e a listagem pode ter caído bem no meio.
func (a *varredor) conferirAusentes(espacos []string, base []modelo.Base) error {
	pedidos := map[string]bool{}
	for _, e := range espacos {
		pedidos[modelo.Chave(e)] = true
	}
	var ausentes []modelo.Caminho
	for _, b := range base {
		if err := a.ctx.Err(); err != nil {
			return err
		}
		espaco, _, _ := strings.Cut(b.Caminho, "/")
		if chave := modelo.Chave(espaco); !pedidos[chave] {
			if !a.incertos[chave] {
				a.incerto(espaco)
			}
			continue
		}
		if a.vistos[modelo.Chave(b.Caminho)] || a.coberto(b.Caminho) {
			continue
		}
		_, err := os.Lstat(a.noDisco(b.Caminho))
		// ENOTDIR: a pasta onde ele estava virou arquivo.
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			a.incerto(b.Caminho)
			continue
		}
		ausentes = append(ausentes, b.Caminho)
	}
	if len(ausentes) == 0 {
		return nil
	}
	mudou, err := a.mudouDepoisDeLida()
	if err != nil || !mudou {
		return err
	}
	for _, c := range ausentes {
		if !a.coberto(c) {
			a.incerto(c)
		}
	}
	return nil
}

// mudouDepoisDeLida procura uma pasta que tenha recebido algo depois da sua vez. O que foi movido
// para ela enquanto a varredura andava não apareceu nem lá nem no lugar antigo.
func (a *varredor) mudouDepoisDeLida() (bool, error) {
	for _, p := range a.lidas {
		if err := a.ctx.Err(); err != nil {
			return false, err
		}
		info, err := os.Lstat(a.noDisco(p.caminho))
		if err != nil || !info.ModTime().Equal(p.mtime) {
			return true, nil
		}
		// Só a data não basta: ela tem pouca precisão, e o FAT nem a atualiza nas pastas.
		entradas, err := os.ReadDir(a.noDisco(p.caminho))
		if err != nil {
			// A que já não abria na primeira vez está em Incertos e não conta como mudança.
			if a.coberto(p.caminho) {
				continue
			}
			return true, nil
		}
		for _, e := range entradas {
			chave := modelo.Chave(p.caminho + "/" + e.Name())
			if !modelo.Ignorado(e.Name()) && !a.vistos[chave] && !a.incertos[chave] {
				return true, nil
			}
		}
	}
	return false, nil
}

// coberto diz se c ou alguma pasta acima já é incerta.
func (a *varredor) coberto(c modelo.Caminho) bool {
	for ; c != "."; c = modelo.Pai(c) {
		if a.incertos[modelo.Chave(c)] {
			return true
		}
	}
	return false
}

// Conferir lê um arquivo só, com as mesmas garantias da varredura: ou o hash é do conteúdo que
// está lá, parado, ou há erro. caminho é absoluto.
func Conferir(ctx context.Context, caminho string) (hash string, info fs.FileInfo, err error) {
	info, err = os.Lstat(caminho)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() || recente(info) {
		return "", nil, errMudando
	}
	a := &varredor{ctx: ctx, raiz: filepath.Dir(caminho)}
	hash, err = a.hash(filepath.Base(caminho), info)
	return hash, info, err
}

// Abrir abre para leitura sem impedir que outros programas renomeiem ou troquem o arquivo.
func Abrir(caminho string) (*os.File, error) { return abrirParaLer(caminho) }

// Passageiro diz se a falha de leitura se resolve sozinha: arquivo sumindo, mudando ou em uso.
func Passageiro(err error) bool {
	return errors.Is(err, errMudando) || errors.Is(err, fs.ErrNotExist) || bloqueado(err)
}

// EhPasta diz se é uma pasta comum, e não um link ou junção para outro lugar.
func EhPasta(info fs.FileInfo) bool { return ehPasta(info) }
