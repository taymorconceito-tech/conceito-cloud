import { useState, type FormEvent } from 'react';
import { ErroDaApi, mensagemDe } from '../comum/api';
import { Dialogo } from '../comum/Dialogo';

export function PedirNome({
  titulo,
  acao,
  inicial = '',
  salvar,
  aoFechar,
}: {
  titulo: string;
  acao: string;
  inicial?: string;
  salvar: (nome: string) => Promise<unknown>;
  aoFechar: () => void;
}) {
  const [nome, setNome] = useState(inicial);
  const [erro, setErro] = useState('');
  const [ocupado, setOcupado] = useState(false);
  const enviar = async (e: FormEvent) => {
    e.preventDefault();
    setOcupado(true);
    try {
      await salvar(nome);
      aoFechar();
    } catch (x) {
      setErro(mensagemDe(x));
      const sugestao =
        x instanceof ErroDaApi && (x.details as { sugestao?: string } | undefined)?.sugestao;
      if (sugestao) setNome(sugestao);
      setOcupado(false);
    }
  };
  return (
    <Dialogo titulo={titulo} aoFechar={aoFechar}>
      <form onSubmit={(e) => void enviar(e)}>
        <label className="text-sm">
          Nome
          <input
            className="campo mt-1"
            value={nome}
            onChange={(e) => setNome(e.target.value)}
            onFocus={(e) => {
              // Deixa a extensão de fora da seleção, como no Windows.
              const ponto = e.target.value.lastIndexOf('.');
              e.target.setSelectionRange(0, ponto > 0 ? ponto : e.target.value.length);
            }}
            autoFocus
            required
          />
        </label>
        {erro && (
          <p role="alert" className="text-perigo mt-2 text-sm">
            {erro}
          </p>
        )}
        <button className="botao botao-principal mt-4 w-full" disabled={ocupado || !nome.trim()}>
          {acao}
        </button>
      </form>
    </Dialogo>
  );
}
