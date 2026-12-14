import { useId, type ReactNode } from 'react';
import { Entra } from './Icones';

export function Grupo({ titulo, children }: { titulo: string; children: ReactNode }) {
  const id = useId();
  return (
    <section aria-labelledby={id}>
      <h2 id={id} className="text-marca mb-2 px-1 text-sm font-semibold">
        {titulo}
      </h2>
      <div className="grupo">{children}</div>
    </section>
  );
}

interface Texto {
  icone?: ReactNode;
  titulo: string;
  detalhe?: ReactNode;
}

const Miolo = ({ icone, titulo, detalhe, idDoDetalhe }: Texto & { idDoDetalhe?: string }) => (
  <>
    {icone && <span className="text-suave">{icone}</span>}
    <span className="min-w-0 flex-1">
      <span className="titulo-da-linha block break-words">{titulo}</span>
      {detalhe && (
        <span id={idDoDetalhe} className="text-suave block text-sm break-words">
          {detalhe}
        </span>
      )}
    </span>
  </>
);

/** Só mostra; [children] é o que fica à direita. */
export const Linha = ({ children, ...texto }: Texto & { children?: ReactNode }) => (
  <div className="linha">
    <Miolo {...texto} />
    {children}
  </div>
);

/** Com `abre`, leva a outra tela ou janela, e mostra a setinha. */
export const LinhaBotao = ({
  aoTocar,
  abre = false,
  perigo = false,
  disabled,
  ...texto
}: Texto & { aoTocar: () => void; abre?: boolean; perigo?: boolean; disabled?: boolean }) => (
  <button
    className={`linha linha-toque ${perigo ? 'text-perigo [&_.text-suave]:text-perigo' : ''}`}
    disabled={disabled}
    onClick={aoTocar}
  >
    <Miolo {...texto} />
    {abre && <Entra className="text-suave size-5" />}
  </button>
);

export function LinhaChave({
  ligada,
  aoMudar,
  ...texto
}: Texto & { ligada: boolean; aoMudar: (ligar: boolean) => void }) {
  const id = useId();
  return (
    <label className="linha linha-toque">
      <Miolo {...texto} idDoDetalhe={id} />
      <input
        type="checkbox"
        role="switch"
        className="chave"
        checked={ligada}
        aria-label={texto.titulo}
        aria-describedby={id}
        onChange={(e) => aoMudar(e.target.checked)}
      />
    </label>
  );
}
