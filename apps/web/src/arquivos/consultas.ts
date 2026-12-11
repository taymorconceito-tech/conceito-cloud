import type { EspacoResumo, PaginaDeItens } from '@conceito/shared';
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';
import { api } from '../comum/api';

export const useEspacos = () =>
  useQuery({
    queryKey: ['espacos'],
    queryFn: () => api<EspacoResumo[]>('/espacos'),
    staleTime: Infinity,
  });

export const usePasta = (espacoId: string, pastaId: string | null) =>
  useInfiniteQuery({
    queryKey: ['itens', espacoId, pastaId],
    initialPageParam: null as string | null,
    queryFn: ({ pageParam }) => {
      const q = new URLSearchParams();
      if (pastaId) q.set('pasta', pastaId);
      if (pageParam) q.set('cursor', pageParam);
      return api<PaginaDeItens>(`/espacos/${espacoId}/itens?${q}`);
    },
    getNextPageParam: (p) => p.proximo,
  });

/** Qualquer alteração pode mexer em mais de uma lista: atualiza todas as que estão na tela. */
export function useAtualizar() {
  const c = useQueryClient();
  return useCallback(() => {
    for (const chave of ['itens', 'busca', 'lixeira', 'versoes', 'disco']) {
      void c.invalidateQueries({ queryKey: [chave] });
    }
  }, [c]);
}
