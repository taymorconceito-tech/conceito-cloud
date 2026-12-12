import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useState } from 'react';
import { Navigate, Route, Routes } from 'react-router';
import { AuthProvider, useAuth } from './acesso/AuthContext';
import { Casca, Inicio } from './Casca';
import { ErroDaApi } from './comum/api';
import { Avisos } from './comum/Avisos';
import { Arquivos } from './paginas/Arquivos';
import { ConectarComputador } from './paginas/ConectarComputador';
import { Configuracoes } from './paginas/Configuracoes';
import { Entrar } from './paginas/Entrar';
import { Lixeira } from './paginas/Lixeira';

const novoCliente = () =>
  new QueryClient({
    defaultOptions: {
      queries: {
        // Erro de permissão ou de dado não melhora tentando de novo.
        retry: (n, e) => n < 2 && !(e instanceof ErroDaApi && e.status >= 400 && e.status < 500),
      },
    },
  });

export function App() {
  const [cliente] = useState(novoCliente);
  return (
    <QueryClientProvider client={cliente}>
      <Avisos>
        <AuthProvider>
          <Conteudo />
        </AuthProvider>
      </Avisos>
    </QueryClientProvider>
  );
}

function Conteudo() {
  const { estado } = useAuth();
  if (estado.fase === 'carregando') return <p className="text-suave p-8">Carregando…</p>;
  if (estado.fase !== 'dentro') return <Entrar />;
  return (
    <Routes>
      <Route path="/conectar-computador" element={<ConectarComputador />} />
      <Route element={<Casca />}>
        <Route index element={<Inicio />} />
        <Route path="/e/:espacoId/:pastaId?" element={<Arquivos />} />
        <Route path="/lixeira" element={<Lixeira />} />
        <Route path="/configuracoes" element={<Configuracoes />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}
