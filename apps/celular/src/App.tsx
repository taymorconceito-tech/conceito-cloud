import { useCallback, useEffect, useState } from 'react';
import { Entrar } from './Entrar';
import { Inicio } from './Inicio';
import { comoErro, ponte, type EstadoDoApp } from './ponte';

export function App() {
  const [estado, setEstado] = useState<EstadoDoApp>();
  const [erro, setErro] = useState('');
  const atualizar = useCallback(
    () =>
      ponte.estado().then(
        (e) => {
          setEstado(e);
          setErro('');
        },
        (e) => setErro(comoErro(e).message),
      ),
    [],
  );

  useEffect(() => {
    void atualizar();
    // As permissões são dadas fora do app, e o envio anda sozinho.
    const relogio = setInterval(() => {
      if (!document.hidden) void atualizar();
    }, 2000);
    return () => clearInterval(relogio);
  }, [atualizar]);

  return (
    <main className="mx-auto flex max-w-xl flex-col gap-4 p-4">
      <h1 className="text-marca text-2xl font-semibold">Conceito Cloud</h1>
      {erro && <p role="alert">{erro}</p>}
      {estado &&
        (estado.conta && !estado.bloqueio ? (
          <Inicio estado={estado} atualizar={atualizar} />
        ) : (
          <Entrar estado={estado} aoEntrar={atualizar} />
        ))}
    </main>
  );
}
