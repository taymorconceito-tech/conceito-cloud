import type { Item } from '@conceito/shared';
import { useState } from 'react';
import { mensagemDe } from '../comum/api';
import { Dialogo } from '../comum/Dialogo';
import { useEspacos, usePasta } from './consultas';

export interface LocalEscolhido {
  espacoId: string;
  pastaId: string | null;
}

export function EscolherPasta({
  titulo,
  acao,
  inicio,
  excluidos,
  aviso,
  aoEscolher,
  aoFechar,
}: {
  titulo: string;
  acao: string;
  inicio: LocalEscolhido;
  /** Pastas que estão sendo movidas: não podem ser o destino. */
  excluidos: Item[];
  /** Algo a saber antes de confirmar este destino. */
  aviso?: (espacoId: string) => string | undefined;
  aoEscolher: (l: LocalEscolhido) => void;
  aoFechar: () => void;
}) {
  const [local, setLocal] = useState(inicio);
  const espacos = useEspacos();
  const q = usePasta(local.espacoId, local.pastaId);
  const pastas = (q.data?.pages.flatMap((p) => p.itens) ?? []).filter(
    (i) => i.tipo === 'pasta' && !excluidos.some((e) => e.id === i.id),
  );
  const trilha = q.data?.pages[0]?.trilha ?? [];
  const ir = (pastaId: string | null) => setLocal({ ...local, pastaId });

  return (
    <Dialogo titulo={titulo} aoFechar={aoFechar}>
      <label className="text-sm">
        Espaço
        <select
          className="campo mt-1"
          value={local.espacoId}
          onChange={(e) => setLocal({ espacoId: e.target.value, pastaId: null })}
        >
          {espacos.data?.map((e) => (
            <option key={e.id} value={e.id}>
              {e.nome}
            </option>
          ))}
        </select>
      </label>
      <p className="mt-4 truncate text-sm font-medium">
        {['Início', ...trilha.map((t) => t.nome)].join(' / ')}
      </p>
      <ul className="border-linha mt-2 h-56 overflow-y-auto rounded-md border text-sm">
        {local.pastaId && (
          <li>
            <button
              className="hover:bg-realce text-suave min-h-11 w-full px-3 text-left"
              onClick={() => ir(trilha.at(-2)?.id ?? null)}
            >
              Voltar uma pasta
            </button>
          </li>
        )}
        {pastas.map((p) => (
          <li key={p.id}>
            <button
              className="hover:bg-realce min-h-11 w-full truncate px-3 text-left"
              onClick={() => ir(p.id)}
            >
              {p.nome}
            </button>
          </li>
        ))}
        {q.isSuccess && !pastas.length && (
          <li className="text-suave p-3">Não há pastas aqui dentro</li>
        )}
        {q.isError && <li className="p-3">{mensagemDe(q.error)}</li>}
        {q.hasNextPage && (
          <li>
            <button
              className="min-h-11 w-full px-3 text-left"
              onClick={() => void q.fetchNextPage()}
            >
              Mostrar mais
            </button>
          </li>
        )}
      </ul>
      {aviso?.(local.espacoId) && <p className="mt-3 text-sm">{aviso(local.espacoId)}</p>}
      <button
        className="botao botao-principal mt-4 w-full"
        disabled={!q.isSuccess}
        onClick={() => aoEscolher(local)}
      >
        {acao}
      </button>
    </Dialogo>
  );
}
