import { useCallback, useEffect, useState } from 'react';
import { Barra, Conteudo } from './Barra';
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

  if (estado?.conta && !estado.bloqueio) {
    return <Inicio estado={estado} atualizar={atualizar} aviso={erro} />;
  }
  return (
    <>
      <Barra titulo="Conceito Cloud" />
      <Conteudo>
        {erro && <p role="alert">{erro}</p>}
        {estado && <Entrar estado={estado} aoEntrar={atualizar} />}
      </Conteudo>
    </>
  );
}
