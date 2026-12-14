import { useState, type SubmitEvent } from 'react';
import { Autorizar } from './Autorizar';
import { Caminho } from './Caminho';
import { comoErro, ponte, type EstadoDoApp, type Modo } from './ponte';

export function Entrar({
  estado,
  aoEntrar,
}: {
  estado: EstadoDoApp;
  aoEntrar: () => Promise<void>;
}) {
  const [modo, setModo] = useState(estado.conta?.modo ?? 'ssh');
  const [servidor, setServidor] = useState(estado.conta?.servidor ?? '');
  const [email, setEmail] = useState(estado.conta?.email ?? '');
  const [senha, setSenha] = useState('');
  const [comSenha, setComSenha] = useState(false);
  const [ocupado, setOcupado] = useState<'google' | 'senha'>();
  const [erro, setErro] = useState('');
  const [comando, setComando] = useState('');

  async function entrar(comGoogle: boolean) {
    setOcupado(comGoogle ? 'google' : 'senha');
    setErro('');
    setComando('');
    try {
      await ponte.entrar({ modo, servidor, ...(comGoogle ? { google: true } : { email, senha }) });
      await aoEntrar();
    } catch (falha) {
      const f = comoErro(falha);
      if (f.code === 'nao_autorizado' && f.data?.comando) setComando(f.data.comando);
      else if (f.code !== 'cancelado') setErro(f.message);
    } finally {
      setOcupado(undefined);
    }
  }
  const mudar = (novo: { modo: Modo; servidor: string }) => {
    setModo(novo.modo);
    setServidor(novo.servidor);
  };
  const enviar = (e: SubmitEvent) => {
    e.preventDefault();
    void entrar(!comSenha);
  };

  return (
    <form onSubmit={enviar} className="cartao">
      {estado.bloqueio && <p role="alert">{estado.bloqueio}</p>}
      <Caminho modo={modo} servidor={servidor} aoMudar={mudar} />
      {comSenha && (
        <>
          <label>
            E-mail
            <input
              className="campo"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
            />
          </label>
          <label>
            Senha de app
            <input
              className="campo"
              type="password"
              value={senha}
              onChange={(e) => setSenha(e.target.value)}
              autoComplete="off"
              required
            />
          </label>
          <p className="text-suave text-sm">
            Crie a senha de app na nuvem, pelo computador, em Configurações. Não é a senha do
            Google.
          </p>
        </>
      )}
      <button className="botao" disabled={Boolean(ocupado)}>
        {ocupado ? 'Conectando…' : comSenha ? 'Entrar' : 'Entrar com o Google'}
      </button>
      {ocupado === 'google' || (ocupado && modo === 'tailscale') ? (
        <>
          <p className="text-suave text-sm">
            Continue no navegador que vai se abrir.
            {modo === 'tailscale' &&
              ' Se ele pedir primeiro a conta do Tailscale, entre e volte para cá: o login do Google abre em seguida.'}
          </p>
          <button type="button" className="botao-leve" onClick={() => void ponte.cancelarEntrada()}>
            Cancelar
          </button>
        </>
      ) : (
        <button
          type="button"
          className="botao-leve"
          disabled={Boolean(ocupado)}
          onClick={() => setComSenha(!comSenha)}
        >
          {comSenha ? 'Entrar com o Google' : 'Usar uma senha de app'}
        </button>
      )}
      {erro && (
        <p role="alert" className="text-perigo">
          {erro}
        </p>
      )}
      {comando && <Autorizar comando={comando} depois="entre de novo" />}
    </form>
  );
}
