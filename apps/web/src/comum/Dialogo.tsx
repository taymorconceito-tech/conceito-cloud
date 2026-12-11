import { useEffect, useRef, type ReactNode } from 'react';

/** Usa o <dialog> nativo: foco preso, Esc e fundo inerte já vêm prontos. */
export function Dialogo({
  titulo,
  aoFechar,
  children,
  largo = false,
}: {
  titulo: string;
  aoFechar: () => void;
  children: ReactNode;
  largo?: boolean;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current!;
    if (!d.open) d.showModal();
    return () => d.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={titulo}
      onCancel={(e) => {
        e.preventDefault();
        aoFechar();
      }}
      className={`w-[calc(100%-2rem)] rounded-lg p-0 ${largo ? 'max-w-5xl' : 'max-w-md'}`}
    >
      <div className="flex items-center gap-4 px-5 pt-4">
        <h2 className="min-w-0 flex-1 truncate text-lg font-semibold">{titulo}</h2>
        <button className="text-suave min-h-10 px-2 text-sm" onClick={aoFechar}>
          Fechar
        </button>
      </div>
      <div className="p-5 pt-3">{children}</div>
    </dialog>
  );
}
