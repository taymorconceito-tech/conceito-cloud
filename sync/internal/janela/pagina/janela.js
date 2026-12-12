// Mostra o que o programa manda e devolve os cliques. Todo texto entra por textContent: nomes de
// arquivos vêm de outras pessoas.
const senha = location.hash.slice(1);
const $ = (s, em = document) => em.querySelector(s);
let estado = {};
let confirmando = '';
let ocupado = false;

const escrever = (campo, texto) => {
  for (const el of document.querySelectorAll(`[data-campo="${campo}"]`)) {
    if (el.textContent !== texto) el.textContent = texto;
    el.hidden = !texto;
  }
};

const mostrarErro = (texto) => {
  const p = $('section:not([hidden]) .erro');
  if (!p) return;
  p.textContent = texto;
  p.hidden = !texto;
};

async function agir(acao, dados = {}, botao) {
  if (ocupado) return;
  ocupado = true;
  mostrarErro('');
  const texto = botao?.textContent;
  if (botao) {
    botao.disabled = true;
    if (botao.dataset.ocupado) botao.textContent = botao.dataset.ocupado;
  }
  try {
    const r = await fetch('/acao', {
      method: 'POST',
      headers: { 'X-Senha': senha, 'Content-Type': 'application/json' },
      body: JSON.stringify({ acao, ...dados }),
    });
    const { erro } = await r.json();
    if (erro) mostrarErro(erro[0].toUpperCase() + erro.slice(1));
  } catch {
    mostrarErro('O programa não respondeu. Feche esta janela e abra de novo.');
  } finally {
    ocupado = false;
    if (botao) {
      botao.disabled = false;
      if (botao.dataset.ocupado) botao.textContent = texto;
    }
    desenhar();
  }
}

// Só o campo do caminho escolhido aparece, e só ele é obrigatório.
function trocarCaminho() {
  const f = $('form');
  const ssh = f.elements.por.value === 'ssh';
  $('#por-ssh').hidden = !ssh;
  $('#por-endereco').hidden = ssh;
  f.elements.ssh.required = ssh;
  f.elements.servidor.required = !ssh;
}

function desenhar() {
  const e = estado;
  for (const s of document.querySelectorAll('section')) {
    const abrir = s.id === e.tela;
    if (abrir && s.hidden && e.tela === 'entrar') {
      // Só ao chegar nesta tela: depois vale o que a pessoa digitou.
      const f = $('form', s);
      for (const campo of ['servidor', 'ssh', 'pasta']) f.elements[campo].value = e[campo];
      f.elements.por.value = e.servidor ? 'endereco' : 'ssh';
      s.hidden = false;
      trocarCaminho();
      (e.servidor || e.ssh ? $('.principal', f) : f.elements.ssh).focus();
    }
    s.hidden = !abrir;
  }
  escrever('rodape', e.versao ? `Versão ${e.versao}` : '');
  if (e.tela === 'fim') escrever('mensagem', e.mensagem);
  if (e.tela === 'instalar' && !ocupado) {
    escrever('tituloInstalar', e.instalada ? 'Atualizar o programa' : 'Seus arquivos da nuvem, numa pasta do Windows');
    escrever(
      'textoInstalar',
      e.instalada
        ? `Está instalada a versão ${e.instalada}. A conta e os arquivos continuam como estão.`
        : 'O que você mudar na pasta sobe para a nuvem, e o que mudar na nuvem desce para a pasta. Não precisa de senha de administrador.',
    );
    $('#instalar button').textContent = e.instalada ? 'Atualizar' : 'Instalar';
  }
  if (e.tela === 'entrar') {
    escrever('comando', e.comando);
    $('#autorizar').hidden = !e.comando;
  }
  if (e.tela !== 'painel') return;

  for (const campo of ['titulo', 'detalhe', 'usuario', 'pasta']) escrever(campo, e[campo]);
  escrever('servidor', e.ssh ? `${e.ssh}, por SSH` : e.servidor.replace(/^https:\/\//, ''));
  $('#figura').dataset.atual = e.figura;
  $('#pausar').textContent = e.pausado ? 'Retomar' : 'Pausar';
  $('#pausar').disabled = e.exclusoes > 0;
  $('[data-acao="sincronizar"]').disabled = e.pausado || e.exclusoes > 0 || e.figura === 'sincronizando';
  $('#inicio').hidden = !e.temInicio;
  if (!ocupado) $('#inicio input').checked = e.inicio;

  $('#exclusoes').hidden = !e.exclusoes;
  if (confirmando !== e.pedido) confirmando = '';
  const itens = e.exclusoes === 1 ? '1 item' : `${e.exclusoes} itens`;
  escrever(
    'perguntaExclusoes',
    confirmando
      ? `Excluir mesmo ${itens} neste computador e na nuvem? O que for excluído fica 30 dias guardado.`
      : `${itens} ${e.exclusoes === 1 ? 'foi excluído' : 'foram excluídos'} de uma vez. Foi de propósito? Nada muda até você escolher.`,
  );
  $('#excluir').textContent = confirmando ? `Sim, excluir ${itens}` : 'Excluir nos dois lados';

  const avisos = e.avisos ?? [];
  $('#avisos').hidden = !avisos.length;
  $('#avisos summary').textContent =
    avisos.length === 1 ? '1 item ficou de fora' : `${avisos.length} itens ficaram de fora`;
  const lista = $('#avisos ul');
  const chave = JSON.stringify(avisos);
  if (lista.dataset.chave !== chave) {
    lista.dataset.chave = chave;
    lista.replaceChildren(
      ...avisos.map((a) => {
        const li = document.createElement('li');
        const motivo = document.createElement('span');
        motivo.textContent = a.motivo;
        li.append(a.caminho, motivo);
        return li;
      }),
    );
  }
}

for (const b of document.querySelectorAll('[data-acao]')) {
  b.addEventListener('click', () => void agir(b.dataset.acao, { pedido: estado.pedido }, b));
}
$('#pausar').addEventListener('click', (ev) =>
  void agir(estado.pausado ? 'retomar' : 'pausar', {}, ev.currentTarget),
);
$('#excluir').addEventListener('click', (ev) => {
  if (!confirmando) {
    confirmando = estado.pedido;
    desenhar();
    return;
  }
  void agir('excluir', { pedido: confirmando }, ev.currentTarget);
  confirmando = '';
});
$('#inicio input').addEventListener('change', (ev) => void agir('inicio', { ligar: ev.currentTarget.checked }));
// Fora de agir: o pedido do Google ainda está em andamento, e termina com este.
$('#desistir').addEventListener('click', () =>
  void fetch('/acao', {
    method: 'POST',
    headers: { 'X-Senha': senha, 'Content-Type': 'application/json' },
    body: JSON.stringify({ acao: 'cancelar' }),
  }).catch(() => {}),
);
$('#cancelar').addEventListener('click', () => window.close());
for (const r of $('form').elements.por) r.addEventListener('change', trocarCaminho);
$('#copiar').addEventListener('click', async (ev) => {
  const b = ev.currentTarget;
  const codigo = $('#autorizar code');
  getSelection().selectAllChildren(codigo); // se a cópia falhar, já está selecionado
  try {
    await navigator.clipboard.writeText(codigo.textContent);
    b.textContent = 'Copiado';
    setTimeout(() => (b.textContent = 'Copiar o comando'), 2000);
  } catch {
    b.textContent = 'Selecionado: copie com Ctrl+C';
  }
});
$('form').addEventListener('submit', (ev) => {
  ev.preventDefault();
  const f = ev.currentTarget;
  const { por, ...dados } = Object.fromEntries(new FormData(f));
  dados[por === 'ssh' ? 'servidor' : 'ssh'] = '';
  if (ocupado) return;
  const esperar = (sim) => {
    $('#esperando').hidden = !sim;
    $('#dica-google').hidden = sim;
  };
  esperar(true);
  void agir('google', dados, $('.principal', f)).finally(() => esperar(false));
});

const ligacao = new EventSource(`/estado?senha=${encodeURIComponent(senha)}`);
const acabou = () => {
  ligacao.close();
  window.close();
  // Numa aba comum o navegador não deixa fechar: resta avisar.
  estado = { tela: 'fim', mensagem: 'O programa terminou aqui', versao: '' };
  desenhar();
};
ligacao.addEventListener('estado', (ev) => {
  estado = JSON.parse(ev.data);
  desenhar();
});
ligacao.addEventListener('fechar', acabou);
let falhas = 0;
ligacao.addEventListener('open', () => (falhas = 0));
ligacao.addEventListener('error', () => {
  // O programa pode ter sido fechado sem avisar.
  if (++falhas >= 3) acabou();
});
