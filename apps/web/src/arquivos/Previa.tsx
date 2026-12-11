import type { Item } from '@conceito/shared';
import { useEffect, useRef, useState } from 'react';
import { baixar, urlConteudo } from '../comum/api';
import { Dialogo } from '../comum/Dialogo';

type Tipo = 'imagem' | 'video' | 'audio' | 'pdf' | 'texto';
const EXTENSOES: Record<Tipo, string[]> = {
  imagem: ['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp'],
  video: ['mp4', 'm4v', 'mov', 'webm'],
  audio: ['mp3', 'm4a', 'ogg', 'wav'],
  pdf: ['pdf'],
  texto: ['txt', 'md', 'csv', 'log', 'json'],
};
const TEXTO_MAXIMO = 1024 * 1024;

export function tipoDePrevia(item: Item): Tipo | null {
  if (item.tipo !== 'arquivo') return null;
  const ext = item.nome.split('.').at(-1)!.toLowerCase();
  const tipo = (Object.keys(EXTENSOES) as Tipo[]).find((t) => EXTENSOES[t].includes(ext)) ?? null;
  return tipo === 'texto' && item.tamanho > TEXTO_MAXIMO ? null : tipo;
}

export function Previa({ item, aoFechar }: { item: Item; aoFechar: () => void }) {
  // A ETag na URL evita mostrar a versão antiga de um arquivo que acabou de mudar.
  const url = `${urlConteudo(item.id, true)}&v=${item.etag.slice(0, 16)}`;
  const tipo = tipoDePrevia(item);
  return (
    <Dialogo titulo={item.nome} aoFechar={aoFechar} largo>
      <div className="flex max-h-[70dvh] min-h-40 flex-col items-center overflow-auto">
        {tipo === 'imagem' && (
          <img src={url} alt={item.nome} className="max-h-[70dvh] max-w-full" />
        )}
        {tipo === 'video' && (
          <video src={url} controls playsInline className="max-h-[70dvh] max-w-full" />
        )}
        {tipo === 'audio' && <audio src={url} controls className="w-full" />}
        {tipo === 'pdf' && <PreviaPdf url={url} />}
        {tipo === 'texto' && <PreviaTexto url={url} />}
      </div>
      <button className="botao mt-4" onClick={() => baixar(urlConteudo(item.id))}>
        Baixar
      </button>
    </Dialogo>
  );
}

function PreviaTexto({ url }: { url: string }) {
  const [texto, setTexto] = useState('Carregando…');
  useEffect(() => {
    let ativo = true;
    fetch(url)
      .then((r) => (r.ok ? r.text() : Promise.reject(new Error())))
      .catch(() => 'Não foi possível abrir este arquivo.')
      .then((t) => ativo && setTexto(t));
    return () => {
      ativo = false;
    };
  }, [url]);
  return <pre className="w-full text-sm break-words whitespace-pre-wrap">{texto}</pre>;
}

/** O pdf.js desenha as páginas em canvas: nada do PDF roda com acesso à sessão. */
function PreviaPdf({ url }: { url: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [estado, setEstado] = useState('Carregando…');
  useEffect(() => {
    let ativo = true;
    let fechar = () => {};
    void (async () => {
      try {
        const pdfjs = await import('pdfjs-dist');
        const worker = await import('pdfjs-dist/build/pdf.worker.min.mjs?url');
        pdfjs.GlobalWorkerOptions.workerSrc = worker.default;
        const tarefa = pdfjs.getDocument({ url });
        fechar = () => void tarefa.destroy();
        const doc = await tarefa.promise;
        const largura = ref.current?.clientWidth ?? 800;
        const paginas = Math.min(doc.numPages, 50);
        for (let n = 1; n <= paginas && ativo; n++) {
          const pagina = await doc.getPage(n);
          const base = pagina.getViewport({ scale: 1 });
          const escala = (Math.min(largura, 1000) / base.width) * Math.min(devicePixelRatio, 2);
          const viewport = pagina.getViewport({ scale: escala });
          const canvas = document.createElement('canvas');
          canvas.width = viewport.width;
          canvas.height = viewport.height;
          canvas.className = 'mx-auto mb-3 w-full max-w-[1000px]';
          canvas.setAttribute('aria-label', `Página ${n}`);
          await pagina.render({ canvas, viewport }).promise;
          if (ativo) ref.current?.append(canvas);
        }
        if (ativo) {
          const resto = doc.numPages - paginas;
          setEstado(resto > 0 ? `Mais ${resto} páginas: baixe o arquivo para ver tudo.` : '');
        }
      } catch {
        if (ativo) setEstado('Não foi possível abrir este PDF. Baixe o arquivo para ver.');
      }
    })();
    const alvo = ref.current;
    return () => {
      ativo = false;
      fechar();
      alvo?.replaceChildren();
    };
  }, [url]);
  return (
    <>
      <div ref={ref} className="w-full" />
      {estado && <p className="text-suave text-sm">{estado}</p>}
    </>
  );
}
