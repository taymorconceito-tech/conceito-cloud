import { createContext, use, useCallback, useState, type ReactNode } from 'react';
import { mensagemDe } from './api';

type Avisar = (texto: string, erro?: boolean) => void;
const Contexto = createContext<Avisar>(() => {});

export function Avisos({ children }: { children: ReactNode }) {
  const [avisos, setAvisos] = useState<{ id: number; texto: string; erro: boolean }[]>([]);
  const avisar = useCallback<Avisar>((texto, erro = false) => {
    const id = Math.random();
    setAvisos((a) => [...a.slice(-2), { id, texto, erro }]);
    setTimeout(() => setAvisos((a) => a.filter((x) => x.id !== id)), erro ? 8000 : 4000);
  }, []);
  return (
    <Contexto value={avisar}>
      {children}
      <div
        role="status"
        className="pointer-events-none fixed inset-x-4 bottom-4 z-50 flex flex-col items-center gap-2"
      >
        {avisos.map((a) => (
          <p
            key={a.id}
            className={`bg-tinta text-fundo max-w-lg rounded-md px-4 py-3 text-sm ${a.erro ? 'font-semibold' : ''}`}
          >
            {a.texto}
          </p>
        ))}
      </div>
    </Contexto>
  );
}

export const useAvisar = () => use(Contexto);

/** Roda uma ação e mostra o erro, se houver. Devolve se deu certo. */
export function useTentar() {
  const avisar = useAvisar();
  return useCallback(
    async (acao: () => Promise<unknown>, sucesso?: string): Promise<boolean> => {
      try {
        await acao();
        if (sucesso) avisar(sucesso);
        return true;
      } catch (e) {
        avisar(mensagemDe(e), true);
        return false;
      }
    },
    [avisar],
  );
}
