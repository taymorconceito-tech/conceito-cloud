import { useEffect, useRef, type ReactNode } from 'react';
import { ponte } from './ponte';

/** Uma tela que se abre por cima de outra. O botão e o gesto de voltar do Android fazem o mesmo. */
export function Tela({
  titulo,
  aoVoltar,
  children,
}: {
  titulo: string;
  aoVoltar: () => void;
  children: ReactNode;
}) {
  const voltar = useRef(aoVoltar);
  useEffect(() => {
    voltar.current = aoVoltar;
  });

  useEffect(() => {
    // Só com uma tela destas aberta: sem ninguém ouvindo, o Android sai do app, como sempre.
    const ouvinte = ponte.addListener('voltar', () => {
      const janela = document.querySelector('dialog[open]');
      if (janela) janela.dispatchEvent(new Event('cancel', { cancelable: true }));
      else voltar.current();
    });
    return () => void ouvinte.then((o) => o.remove());
  }, []);

  // Com chaves: no Chrome novo scrollTo devolve uma Promise, que o React tomaria por limpeza.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [titulo]);

  return (
    <>
      <div className="flex items-center gap-3">
        <button className="botao-leve shrink-0" onClick={aoVoltar}>
          ← Voltar
        </button>
        <h2 className="min-w-0 text-lg font-semibold break-words">{titulo}</h2>
      </div>
      {children}
    </>
  );
}
