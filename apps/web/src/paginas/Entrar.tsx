import { useState, type FormEvent } from 'react';
import { useAuth } from '../acesso/AuthContext';

export function Entrar() {
  const { estado, entrarGoogle, entrarEmergencia, voltar } = useAuth();
  const [emergencia, setEmergencia] = useState(false);
  const [ocupado, setOcupado] = useState(false);

  const fazer = async (acao: () => Promise<void>) => {
    setOcupado(true);
    await acao();
    setOcupado(false);
  };
  const enviar = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    void fazer(() => entrarEmergencia(String(f.get('email')), String(f.get('senha'))));
  };

  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center gap-6 p-6">
      <div>
        <img src="/icone.svg" alt="" className="mb-5 size-12 rounded-lg" />
        <h1 className="text-2xl font-semibold">Conceito Cloud</h1>
      </div>
      {estado.fase === 'negado' ? (
        <>
          <p role="alert">
            Esta conta Google não tem acesso. Peça ao administrador para autorizar o seu e-mail.
          </p>
          <button className="botao" onClick={voltar}>
            Entrar com outra conta
          </button>
        </>
      ) : (
        <>
          {estado.fase === 'fora' && estado.erro && (
            <p role="alert" className="text-perigo text-sm">
              {estado.erro}
            </p>
          )}
          {emergencia ? (
            <form onSubmit={enviar} className="flex flex-col gap-4">
              <label className="text-sm">
                E-mail do administrador
                <input
                  className="campo mt-1"
                  name="email"
                  type="email"
                  autoComplete="username"
                  required
                />
              </label>
              <label className="text-sm">
                Senha de emergência
                <input
                  className="campo mt-1"
                  name="senha"
                  type="password"
                  autoComplete="current-password"
                  required
                />
              </label>
              <button className="botao botao-principal" disabled={ocupado}>
                Entrar
              </button>
            </form>
          ) : (
            <button
              className="botao botao-principal min-h-12"
              disabled={ocupado}
              onClick={() => void fazer(entrarGoogle)}
            >
              {ocupado ? 'Entrando…' : 'Entrar com o Google'}
            </button>
          )}
          <button
            className="text-suave min-h-10 text-sm underline underline-offset-4"
            onClick={() => setEmergencia(!emergencia)}
          >
            {emergencia ? 'Entrar com o Google' : 'Acesso de emergência'}
          </button>
        </>
      )}
    </main>
  );
}
