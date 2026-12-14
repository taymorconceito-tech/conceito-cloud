import type { ReactNode } from 'react';

/** A barra fixa no alto: voltar à esquerda, o nome da tela e, no início, a engrenagem. */
export function Barra({
  titulo,
  esquerda,
  direita,
}: {
  titulo: string;
  esquerda?: ReactNode;
  direita?: ReactNode;
}) {
  return (
    <header className="barra">
      <div className="mx-auto flex min-h-14 max-w-xl items-center gap-1 px-1">
        {esquerda}
        <h1
          className={`min-w-0 flex-1 py-2 text-xl leading-tight font-semibold break-words ${esquerda ? '' : 'pl-3'}`}
        >
          {titulo}
        </h1>
        {direita}
      </div>
    </header>
  );
}

export function BotaoDaBarra({
  nome,
  aoTocar,
  children,
}: {
  nome: string;
  aoTocar: () => void;
  children: ReactNode;
}) {
  return (
    <button className="botao-barra" aria-label={nome} onClick={aoTocar}>
      {children}
    </button>
  );
}

export const Conteudo = ({ children }: { children: ReactNode }) => (
  <main className="mx-auto flex max-w-xl flex-col gap-6 p-4 pb-10">{children}</main>
);
