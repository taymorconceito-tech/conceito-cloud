package cloud.conceito.motor

import java.io.File
import java.io.IOException
import java.security.MessageDigest

data class Resultado(val enviados: Int, val jaEstavam: Int, val erros: Int)

/** O arquivo em andamento, para a tela. */
data class Andamento(val nome: String, val feito: Long, val total: Long, val faltam: Int)

/**
 * Uma rodada: acha o que é novo em cada pasta e envia, um de cada vez. Pode parar a qualquer momento e
 * continuar na próxima. Não apaga nem altera nada, no celular ou na nuvem.
 */
class Remessa(
    private val nuvem: Nuvem,
    private val registro: Registro,
    private val seguir: () -> Boolean,
    private val aoAndar: (Andamento?) -> Unit = {},
    private val agora: () -> Long = System::currentTimeMillis,
) {
    /** O que há em cada pasta da nuvem, lido uma vez por rodada. */
    private val listagens = HashMap<Local, MutableMap<String, Item>>()

    fun rodar(): Resultado {
        conferirGeracao(nuvem, registro)
        var enviados = 0
        var jaEstavam = 0
        var erros = 0
        // Um por vez: dois ao mesmo tempo poderiam disputar o mesmo nome.
        val fila = registro.pastas().flatMap { p -> procurar(p, registro, agora()).map { p to it } }
        try {
            fila.forEachIndexed { i, (pasta, arquivo) ->
                if (!seguir()) throw Interrompido()
                val faltam = fila.size - i
                aoAndar(Andamento(arquivo.caminho.substringAfterLast('/'), 0, arquivo.tamanho, faltam))
                try {
                    if (enviar(pasta, arquivo, faltam)) enviados++ else jaEstavam++
                } catch (_: ArquivoMudou) {
                    // Fica pendente: na próxima rodada é lido de novo.
                    registro.gravar(arquivo.copy(estado = Estado.PENDENTE, sha256 = null, envio = null))
                } catch (e: Recusa) {
                    // Estes valem para todos os arquivos: insistir não adianta, e erros de senha bloqueiam o acesso.
                    if (e.status == 401 || e.status == 429 || e.status == 507) throw e
                    erros++
                    registro.gravar(arquivo.copy(estado = Estado.ERRO, erro = e.message, envio = null))
                }
            }
        } finally {
            aoAndar(null)
        }
        return Resultado(enviados, jaEstavam, erros)
    }

    /** `true` se enviou; `false` se a nuvem já tinha este conteúdo. */
    private fun enviar(pasta: Pasta, anterior: Arquivo, faltam: Int): Boolean {
        val f = File(pasta.caminho, anterior.caminho)
        val mudou = f.length() != anterior.tamanho || f.lastModified() != anterior.mtime
        var a = if (mudou) throw ArquivoMudou("o arquivo mudou") else anterior
        val sha = a.sha256ParaContinuar() ?: somar(f, seguir)
        // Só a data mudou: o conteúdo já está lá.
        if (a.etag == sha && a.itemId != null) {
            registro.gravar(a.copy(estado = Estado.ENVIADO, sha256 = sha, erro = null, envio = null))
            return false
        }
        a = registro.gravar(a.copy(sha256 = sha))
        val local = destino(pasta, a.caminho)
        val nome = nomeSeguro(a.caminho.substringAfterLast('/'))

        repeat(4) {
            val envio = a.envio?.let { Envio(local, a.envioNome!!, a.mtime, a.envioEsperada.orEmpty(), it) } ?: run {
                when (val vaga = vaga(local, nome, a, sha)) {
                    is Vaga.Pronto -> {
                        confirmar(a, sha, vaga.item.id)
                        return false
                    }
                    is Vaga.Livre -> Envio(local, vaga.nome, a.mtime, vaga.esperada, null)
                }
            }
            try {
                val r = nuvem.enviar(f, a.tamanho, envio, aoCriar = { endereco ->
                    a = registro.gravar(a.copy(envio = endereco, envioNome = envio.nome, envioEsperada = envio.esperada))
                }, seguir = seguir, aoAndar = { feito -> aoAndar(Andamento(nome, feito, a.tamanho, faltam)) })
                // A ETag é o SHA-256 do que chegou lá. Só vale como enviado se for o do celular.
                if (r.etag != sha) {
                    listagens.remove(local)
                    throw ArquivoMudou("o que chegou não é igual ao arquivo")
                }
                confirmar(a, sha, r.itemId)
                listagens[local]?.put(chaveDoNome(envio.nome), Item(r.itemId, envio.nome, false, r.etag))
                return true
            } catch (e: Recusa) {
                // 412: apareceu algo com esse nome. 404: a pasta da nuvem foi movida ou excluída.
                if (e.status != 412 && e.status != 404) throw e
                listagens.remove(local)
                a = registro.gravar(a.copy(envio = null))
                if (e.status == 404) {
                    pastasDaNuvem.clear()
                    listagens.clear()
                    throw ArquivoMudou("a pasta da nuvem mudou")
                }
            }
        }
        throw Recusa(412, "mudou_no_servidor", "Outro aparelho está mexendo neste arquivo na nuvem")
    }

    private fun confirmar(a: Arquivo, sha: String, itemId: String) {
        registro.gravar(a.copy(estado = Estado.ENVIADO, sha256 = sha, itemId = itemId, etag = sha, enviadoEm = agora(), erro = null, envio = null, envioNome = null, envioEsperada = null))
    }

    private sealed interface Vaga {
        /** A nuvem já tem este conteúdo: app reinstalado, ou enviado de outro jeito. */
        class Pronto(val item: Item) : Vaga
        class Livre(val nome: String, val esperada: String) : Vaga
    }

    private fun vaga(local: Local, nome: String, a: Arquivo, sha: String): Vaga {
        val itens = listagens.getOrPut(local) { nuvem.listar(local).associateByTo(HashMap()) { chaveDoNome(it.nome) } }
        var n = 1
        while (true) {
            val candidato = nomeNumerado(nome, n++)
            val la = itens[chaveDoNome(candidato)] ?: return Vaga.Livre(candidato, "")
            if (la.pasta) continue
            if (la.etag == sha) return Vaga.Pronto(la)
            // É a nossa própria versão anterior, sem edição de mais ninguém: vira versão na nuvem.
            if (la.id == a.itemId && la.etag == a.etag) return Vaga.Livre(la.nome, la.etag)
        }
    }

    private val pastasDaNuvem = HashMap<Pair<String, String>, Local>()

    /** Acha a pasta de destino, criando o que faltar. */
    private fun destino(pasta: Pasta, caminho: String): Local {
        val dentro = if ('/' in caminho) caminho.substringBeforeLast('/') else ""
        val partes = (pasta.destino.split('/') + dentro.split('/')).filter { it.isNotBlank() }.map(::nomeSeguro)
        var local = Local(pasta.espacoId, null)
        var trilha = ""
        for (parte in partes) {
            trilha += "/" + chaveDoNome(parte)
            val pai = local
            local = pastasDaNuvem.getOrPut(pasta.espacoId to trilha) {
                val itens = listagens.getOrPut(pai) { nuvem.listar(pai).associateByTo(HashMap()) { chaveDoNome(it.nome) } }
                val existente = itens[chaveDoNome(parte)]
                if (existente != null && !existente.pasta) {
                    throw Recusa(409, "nome_existe", "Na nuvem, \"$parte\" é um arquivo, e não uma pasta")
                }
                val item = existente ?: nuvem.criarPasta(pai, parte).also { itens[chaveDoNome(parte)] = it }
                Local(pasta.espacoId, item.id)
            }
        }
        return local
    }
}

/** Com um envio pela metade, o hash já foi calculado para este mesmo tamanho e data. */
private fun Arquivo.sha256ParaContinuar(): String? = sha256?.takeIf { envio != null }

/** Atualiza o registro com o que há na pasta e devolve o que falta enviar, do mais antigo ao mais novo. */
fun procurar(pasta: Pasta, registro: Registro, agora: Long): List<Arquivo> {
    val conhecidos = registro.arquivos(pasta.id).associateBy { it.caminho }
    val raiz = File(pasta.caminho)
    val pendentes = mutableListOf<Arquivo>()
    fun olhar(dir: File, prefixo: String) {
        // Nulo: sem permissão ou cartão removido. Não quer dizer que os arquivos sumiram.
        for (f in dir.listFiles().orEmpty()) {
            if (ignorado(f.name)) continue
            if (f.isDirectory) {
                // Um atalho poderia levar para fora da pasta escolhida, ou dar voltas.
                if (pasta.subpastas && f.canonicalFile == File(dir.canonicalFile, f.name)) olhar(f, prefixo + f.name + "/")
                continue
            }
            val mtime = f.lastModified()
            if (!f.isFile || aindaGravando(mtime, agora)) continue
            val tamanho = f.length()
            val antes = conhecidos[prefixo + f.name]
            val igual = antes != null && antes.tamanho == tamanho && antes.mtime == mtime
            if (igual && antes!!.estado == Estado.ENVIADO) continue
            pendentes += when {
                antes == null -> registro.gravar(Arquivo(0, pasta.id, prefixo + f.name, tamanho, mtime))
                // Voltou ao celular depois da limpeza: a nuvem é conferida de novo, e o prazo recomeça.
                antes.estado == Estado.LIBERADO -> registro.gravar(Arquivo(antes.id, pasta.id, antes.caminho, tamanho, mtime))
                igual -> antes
                else -> registro.gravar(antes.copy(tamanho = tamanho, mtime = mtime, estado = Estado.PENDENTE, sha256 = null, erro = null, envio = null))
            }
        }
    }
    olhar(raiz, "")
    return pendentes.sortedBy { it.mtime }
}

/** Se a nuvem foi restaurada de um backup, o que se sabia dela não vale mais. */
internal fun conferirGeracao(nuvem: Nuvem, registro: Registro) {
    val atual = nuvem.geracao()
    if (registro.geracao != null && registro.geracao != atual) registro.esquecerEnviados()
    registro.geracao = atual
}

/** O SHA-256 do arquivo. Pode demorar num vídeo grande, e por isso também pode parar. */
internal fun somar(f: File, seguir: () -> Boolean): String {
    val soma = MessageDigest.getInstance("SHA-256")
    try {
        f.inputStream().use { entrada ->
            val buffer = ByteArray(256 shl 10)
            while (true) {
                if (!seguir()) throw Interrompido()
                val n = entrada.read(buffer)
                if (n < 0) break
                soma.update(buffer, 0, n)
            }
        }
    } catch (e: Interrompido) {
        throw e
    } catch (_: IOException) {
        throw ArquivoMudou("não consegui ler o arquivo")
    }
    return soma.digest().joinToString("") { "%02x".format(it) }
}
