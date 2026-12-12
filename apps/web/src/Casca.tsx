import type { FormEvent } from 'react';
import { Navigate, NavLink, Outlet, useNavigate, useSearchParams } from 'react-router';
import { useAuth, useUsuario } from './acesso/AuthContext';
import { useEspacos } from './arquivos/consultas';
import { PainelDeEnvios } from './arquivos/PainelDeEnvios';
import { mensagemDe } from './comum/api';

const aba = ({ isActive }: { isActive: boolean }) =>
  `flex min-h-11 items-center rounded-md px-2.5 text-sm whitespace-nowrap sm:px-3 ${
    isActive ? 'bg-realce font-semibold' : 'text-suave hover:bg-realce'
  }`;

export function Casca() {
  const { sair } = useAuth();
  const usuario = useUsuario();
  const espacos = useEspacos();
  const ir = useNavigate();
  const [parametros] = useSearchParams();
  const inicio = espacos.data?.[0]?.id;
  const buscar = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const q = String(new FormData(e.currentTarget).get('q')).trim();
    if (inicio) void ir(q ? `/e/${inicio}?${new URLSearchParams({ q })}` : `/e/${inicio}`);
  };
  return (
    <div className="mx-auto max-w-6xl px-4 pb-28 sm:px-6">
      <header className="flex flex-wrap items-center gap-x-6 gap-y-2 py-4">
        <NavLink to="/" className="flex items-center gap-3 font-semibold">
          <img src="/icone.svg" alt="" className="size-8 rounded-md" />
          Conceito Cloud
        </NavLink>
        <form role="search" onSubmit={buscar} className="order-last w-full sm:order-none sm:flex-1">
          <input
            key={parametros.get('q')}
            className="campo"
            type="search"
            name="q"
            defaultValue={parametros.get('q') ?? ''}
            aria-label="Buscar pelo nome"
            placeholder="Buscar pelo nome"
          />
        </form>
        <div className="ml-auto flex min-w-0 items-center gap-3">
          <span
            className="text-suave hidden max-w-52 truncate text-sm sm:block"
            title={usuario.email}
          >
            {usuario.email}
          </span>
          <button className="botao" onClick={() => void sair()}>
            Trocar conta ou sair
          </button>
        </div>
      </header>
      <nav
        aria-label="Seções"
        className="mb-5 flex gap-0.5 overflow-x-auto [scrollbar-width:none] sm:gap-1"
      >
        {espacos.data?.map((e) => (
          <NavLink key={e.id} to={`/e/${e.id}`} className={aba}>
            {e.nome}
          </NavLink>
        ))}
        <NavLink to="/lixeira" className={aba}>
          Lixeira
        </NavLink>
        <NavLink to="/configuracoes" className={aba}>
          Configurações
        </NavLink>
      </nav>
      <main>{espacos.isError ? <p role="alert">{mensagemDe(espacos.error)}</p> : <Outlet />}</main>
      <PainelDeEnvios />
    </div>
  );
}

export function Inicio() {
  const espacos = useEspacos();
  const id = espacos.data?.[0]?.id;
  return id ? <Navigate to={`/e/${id}`} replace /> : <p className="text-suave">Carregando…</p>;
}
