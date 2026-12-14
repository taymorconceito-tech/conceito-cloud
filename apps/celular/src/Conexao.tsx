import { useState, type SubmitEvent } from 'react';
import { Autorizar } from './Autorizar';
import { Caminho } from './Caminho';
import { comoErro, ponte, type EstadoDoApp } from './ponte';
import { Tela } from './Tela';

/** Troca o caminho até a mesma nuvem, sem sair da conta. Só vale depois de testado. */
export function Conexao({
  conta,
  aoFechar,
}: {
  conta: NonNullable<EstadoDoApp['conta']>;
  aoFechar: () => void;
}) {
  const [caminho, setCaminho] = useState({ modo: conta.modo, servidor: conta.servidor });
  const [ocupado, setOcupado] = useState(false);
  const [erro, setErro] = useState('');
  const [comando, setComando] = useState('');

  async function salvar(e: SubmitEvent) {
    e.preventDefault();
    setOcupado(true);
    setErro('');
    setComando('');
    try {
      await ponte.definirConexao(caminho);
      aoFechar();
    } catch (falha) {
      const f = comoErro(falha);
      if (f.code === 'nao_autorizado' && f.data?.comando) setComando(f.data.comando);
      else if (f.code !== 'cancelado') setErro(f.message);
      setOcupado(false);
    }
  }

  return (
    <Tela
      titulo="Conexão com a nuvem"
      aoVoltar={() => {
        // Quem sai no meio do teste não quer a troca.
        if (ocupado) void ponte.cancelarEntrada();
        aoFechar();
      }}
    >
      <form className="cartao" onSubmit={(e) => void salvar(e)}>
        <fieldset className="contents" disabled={ocupado}>
          <Caminho
            {...caminho}
            aoMudar={(novo) =>
              // O endereço de um modo não serve no outro.
              setCaminho(
                novo.modo === caminho.modo
                  ? novo
                  : { ...novo, servidor: novo.modo === conta.modo ? conta.servidor : '' },
              )
            }
          />
          <p className="text-suave text-sm">
            O app testa o caminho novo antes de trocar. Se não funcionar, continua no atual.
          </p>
          <button className="botao">{ocupado ? 'Testando…' : 'Testar e salvar'}</button>
        </fieldset>
        {erro && (
          <p role="alert" className="text-perigo">
            {erro}
          </p>
        )}
        {comando && <Autorizar comando={comando} depois="toque em Testar e salvar de novo" />}
      </form>
    </Tela>
  );
}
