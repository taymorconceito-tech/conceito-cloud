import type { UsuarioLogado } from '@conceito/shared';
import { useQueryClient } from '@tanstack/react-query';
import { createContext, use, useCallback, useEffect, useState, type ReactNode } from 'react';
import { api, definirAoPerderSessao, ErroDaApi, mensagemDe } from '../comum/api';

export type Estado =
  | { fase: 'carregando' }
  | { fase: 'fora'; erro?: string }
  | { fase: 'negado' }
  | { fase: 'dentro'; usuario: UsuarioLogado };

interface Auth {
  estado: Estado;
  entrarGoogle: () => Promise<void>;
  entrarEmergencia: (email: string, senha: string) => Promise<void>;
  sair: () => Promise<void>;
  voltar: () => void;
}

const Contexto = createContext<Auth | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [estado, setEstado] = useState<Estado>({ fase: 'carregando' });
  const consultas = useQueryClient();

  const trocar = useCallback(async (idToken: string) => {
    const usuario = await api<UsuarioLogado>('/auth/session', {
      metodo: 'POST',
      corpo: { idToken },
    });
    setEstado({ fase: 'dentro', usuario });
  }, []);

  const tratar = useCallback((e: unknown) => {
    const negado = e instanceof ErroDaApi && e.code === 'acesso_nao_autorizado';
    setEstado(negado ? { fase: 'negado' } : { fase: 'fora', erro: mensagemDe(e) });
  }, []);

  useEffect(() => {
    definirAoPerderSessao(() => {
      consultas.clear();
      setEstado((e) =>
        e.fase === 'dentro' ? { fase: 'fora', erro: 'Sua sessão terminou. Entre de novo' } : e,
      );
    });
    void (async () => {
      try {
        setEstado({ fase: 'dentro', usuario: await api<UsuarioLogado>('/auth/session') });
      } catch (e) {
        if (!(e instanceof ErroDaApi && e.status === 401)) return tratar(e);
        try {
          const token = await (await import('./google')).tokenDoRetorno();
          if (token) await trocar(token);
          else setEstado({ fase: 'fora' });
        } catch (erro) {
          tratar(erro);
        }
      }
    })();
  }, [consultas, tratar, trocar]);

  const auth: Auth = {
    estado,
    entrarGoogle: async () => {
      try {
        const token = await (await import('./google')).entrarComGoogle();
        if (token) await trocar(token);
      } catch (e) {
        tratar(e);
      }
    },
    entrarEmergencia: async (email, senha) => {
      try {
        const usuario = await api<UsuarioLogado>('/auth/emergencia', {
          metodo: 'POST',
          corpo: { email, senha },
        });
        setEstado({ fase: 'dentro', usuario });
      } catch (e) {
        const desligado = e instanceof ErroDaApi && e.status === 404;
        tratar(desligado ? new Error('O acesso de emergência está desligado') : e);
      }
    },
    sair: async () => {
      await api('/auth/logout', { metodo: 'POST' }).catch(() => {});
      // Nada dos arquivos de quem saiu pode ficar na memória da página.
      consultas.clear();
      setEstado({ fase: 'fora' });
    },
    voltar: () => setEstado({ fase: 'fora' }),
  };
  return <Contexto value={auth}>{children}</Contexto>;
}

export function useAuth(): Auth {
  const auth = use(Contexto);
  if (!auth) throw new Error('useAuth fora do AuthProvider');
  return auth;
}

export function useUsuario(): UsuarioLogado {
  const { estado } = useAuth();
  if (estado.fase !== 'dentro') throw new Error('sem usuário');
  return estado.usuario;
}
