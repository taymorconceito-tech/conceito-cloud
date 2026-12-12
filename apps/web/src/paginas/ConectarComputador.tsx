import type { CodigoDoComputador } from '@conceito/shared';
import { useState } from 'react';
import { useSearchParams } from 'react-router';
import { useAuth, useUsuario } from '../acesso/AuthContext';
import { api, mensagemDe } from '../comum/api';
import { irPara } from '../comum/navegar';

/** O programa do Windows abre esta página para a pessoa escolher a conta, e espera a resposta. */
export function ConectarComputador() {
  const { sair, entrarGoogle } = useAuth();
  const usuario = useUsuario();
  const [parametros] = useSearchParams();
  const [ocupado, setOcupado] = useState(false);
  const [erro, setErro] = useState('');

  const ler = (nome: string) => parametros.get(nome) ?? '';
  const porta = Number(ler('porta'));
  const computador = ler('nome').trim().slice(0, 100) || 'Computador';
  const valido =
    Number.isInteger(porta) && porta > 0 && porta < 65536 && ler('estado') && ler('desafio');

  // Só para este computador: o endereço nunca vem do pedido.
  const responder = (resposta: Record<string, string>) =>
    irPara(
      `http://127.0.0.1:${porta}/volta?${new URLSearchParams({ ...resposta, estado: ler('estado') })}`,
    );
  // Sai antes: a conta que já estava aberta no navegador pode não ser a que a pessoa quer.
  const trocarConta = async () => {
    setOcupado(true);
    await sair();
    await entrarGoogle();
    setOcupado(false);
  };
  const conectar = async () => {
    setOcupado(true);
    setErro('');
    try {
      const { codigo } = await api<CodigoDoComputador>('/auth/computador', {
        metodo: 'POST',
        corpo: { nome: computador, desafio: ler('desafio') },
      });
      responder({ codigo });
    } catch (e) {
      setErro(mensagemDe(e));
      setOcupado(false);
    }
  };

  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center gap-6 p-6">
      <div>
        <img src="/icone.svg" alt="" className="mb-5 size-12 rounded-lg" />
        <h1 className="text-2xl font-semibold">Conectar este computador?</h1>
      </div>
      {valido ? (
        <>
          <p>
            O programa da Conceito Cloud em <strong className="break-words">{computador}</strong>{' '}
            vai usar os arquivos da conta que já está aberta neste navegador:
            <strong className="mt-2 block break-words">{usuario.email}</strong>
          </p>
          <p className="text-suave text-sm">
            Continue só se foi você que clicou em “Entrar com o Google” no programa.
          </p>
          {erro && (
            <p role="alert" className="text-perigo text-sm">
              {erro}
            </p>
          )}
          <button
            className="botao botao-principal min-h-12"
            disabled={ocupado}
            onClick={() => void conectar()}
          >
            {ocupado ? 'Conectando…' : 'Conectar'}
          </button>
          <div className="flex flex-wrap gap-3">
            <button className="botao" disabled={ocupado} onClick={() => void trocarConta()}>
              Entrar com outra conta Google
            </button>
            <button
              className="botao"
              disabled={ocupado}
              onClick={() => responder({ cancelado: '1' })}
            >
              Cancelar
            </button>
          </div>
        </>
      ) : (
        <p role="alert">
          Este endereço está incompleto. Volte ao programa e clique em “Entrar com o Google” de
          novo.
        </p>
      )}
    </main>
  );
}
