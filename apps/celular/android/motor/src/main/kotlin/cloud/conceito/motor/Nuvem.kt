package cloud.conceito.motor

import java.io.File
import java.io.IOException
import java.io.RandomAccessFile
import java.net.URI
import java.time.Instant
import java.time.format.DateTimeParseException
import java.util.Base64
import java.util.concurrent.TimeUnit
import okhttp3.Credentials
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okio.BufferedSink
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject

/**
 * Não dá para saber o que o servidor tem. Quem envia espera e tenta de novo; nunca conclui que um
 * arquivo não existe na nuvem (mesma regra do programa do Windows, ADR 0006).
 */
open class SemConexao(mensagem: String, causa: Throwable? = null) : IOException(mensagem, causa)

/** A nuvem respondeu, e a resposta é não. */
class Recusa(val status: Int, val codigo: String, mensagem: String) : IOException(mensagem)

/** O envio deve parar agora: a tela acendeu, o Wi-Fi caiu ou o Android pediu. */
class Interrompido : IOException("interrompido")

/** O arquivo do celular não pôde ser lido, ou mudou durante o envio. */
class ArquivoMudou(mensagem: String) : IOException(mensagem)

private class Recomecar : IOException("envio desconhecido")

data class Usuario(val email: String, val nome: String)
data class Espaco(val id: String, val tipo: String, val nome: String)
data class Item(val id: String, val nome: String, val pasta: Boolean, val etag: String)
data class Local(val espacoId: String, val pastaId: String?)
data class Enviado(val itemId: String, val etag: String)

/** Um envio pela metade, para continuar depois. */
data class Envio(
    val destino: Local,
    val nome: String,
    val mtime: Long,
    /** ETag que deve estar lá agora. Vazia: não pode existir nada com esse nome. */
    val esperada: String,
    val endereco: String?,
)

private const val ENVIOS = "/api/v1/uploads"

/** A API da nuvem (ADR 0005). [base] é só a origem, sem barra no fim. */
class Nuvem(
    private val base: String,
    /** Nula só enquanto se entra pelo navegador. */
    acesso: Acesso?,
    private val pedaco: Long = 8L shl 20,
    private val pausa: (Int) -> Long = { n -> minOf(1000L shl (n - 1), 15_000L) },
) {
    private val credencial = acesso?.let { Credentials.basic(it.email, it.senha, Charsets.UTF_8) }
    private val http = OkHttpClient.Builder()
        // A API nunca redireciona. Seguir mandaria a senha a outro lugar.
        .followRedirects(false)
        .followSslRedirects(false)
        .connectTimeout(15, TimeUnit.SECONDS)
        .writeTimeout(60, TimeUnit.SECONDS)
        // O servidor confere e grava o arquivo inteiro antes de responder ao último pedaço.
        .readTimeout(180, TimeUnit.SECONDS)
        .build()

    fun fechar() {
        http.connectionPool.evictAll()
        http.dispatcher.executorService.shutdown()
    }

    // ---------- chamadas curtas ----------

    fun quem(): Usuario = ler {
        val o = JSONObject(chamar("GET", "/auth/session"))
        Usuario(o.getString("email"), o.getString("nome"))
    }

    /** Sem conta, a nuvem responde de um jeito que só ela tem. */
    fun conferirEndereco() {
        try {
            chamar("GET", "/auth/session")
        } catch (e: Recusa) {
            if (e.codigo == "nao_autenticado") return
            // Sem um código nosso, quem recusou foi outro site.
            if (!e.codigo.startsWith("http_")) throw e
        }
        throw SemConexao("Este endereço não parece ser o da nuvem. Confira")
    }

    /** Troca o código que o navegador trouxe por uma senha de app deste celular. */
    fun trocar(codigo: String, verificador: String): Acesso = ler {
        val o = JSONObject(chamar("POST", "/auth/computador/trocar", JSONObject().put("codigo", codigo).put("verificador", verificador)))
        Acesso(o.getString("usuario"), o.getString("senha"))
    }

    fun espacos(): List<Espaco> = ler {
        JSONArray(chamar("GET", "/espacos")).objetos().map { Espaco(it.getString("id"), it.getString("tipo"), it.getString("nome")) }
    }

    /** Muda quando a nuvem é restaurada de um backup: o que se sabia dela não vale mais. */
    fun geracao(): String = ler { JSONObject(chamar("GET", "/changes?limite=1")).getString("geracao") }

    /** Nulo: excluído, na lixeira ou fora do alcance desta conta. Sem conexão é exceção, e nunca nulo. */
    fun item(id: String): Item? = seExistir { item(JSONObject(chamar("GET", "/itens/$id"))) }

    /** Nulo: a nuvem é de uma versão que ainda não informa o backup. */
    fun backup(): Backup? = seExistir {
        val o = JSONObject(chamar("GET", "/backup"))
        try {
            val inicio = if (o.isNull("inicio")) null else Instant.parse(o.getString("inicio")).toEpochMilli()
            Backup(o.getBoolean("emDia"), inicio, Instant.parse(o.getString("agora")).toEpochMilli())
        } catch (e: DateTimeParseException) {
            throw SemConexao("o endereço respondeu, mas não é a nuvem", e)
        }
    }

    private fun <T> seExistir(fn: () -> T): T? = try {
        ler(fn)
    } catch (e: Recusa) {
        if (e.status == 404) null else throw e
    }

    /** A pasta inteira ou um erro, nunca uma parte: o que faltasse pareceria não existir. */
    fun listar(local: Local): List<Item> {
        val itens = mutableListOf<Item>()
        var cursor: String? = null
        do {
            val url = "$base/api/v1/espacos/${local.espacoId}/itens".toHttpUrl().newBuilder().addQueryParameter("limite", "500")
            local.pastaId?.let { url.addQueryParameter("pasta", it) }
            cursor?.let { url.addQueryParameter("cursor", it) }
            cursor = ler {
                val pagina = JSONObject(texto(Request.Builder().url(url.build()).get()))
                itens += pagina.getJSONArray("itens").objetos().map(::item)
                if (pagina.isNull("proximo")) null else pagina.getString("proximo").ifEmpty { null }
            }
        } while (cursor != null)
        return itens
    }

    fun criarPasta(local: Local, nome: String): Item = ler {
        val corpo = JSONObject().put("nome", nome).put("pastaId", local.pastaId ?: JSONObject.NULL)
        item(JSONObject(chamar("POST", "/espacos/${local.espacoId}/pastas", corpo)))
    }

    private fun item(o: JSONObject) =
        Item(o.getString("id"), o.getString("nome"), o.getString("tipo") == "pasta", o.getString("etag"))

    private fun chamar(metodo: String, caminho: String, corpo: JSONObject? = null): String =
        texto(Request.Builder().url("$base/api/v1$caminho").method(metodo, corpo?.toString()?.toRequestBody(JSON)))

    private fun texto(pedido: Request.Builder): String = fazer(pedido, 200, 201).use { r ->
        try {
            r.body.string()
        } catch (e: IOException) {
            throw SemConexao("a conexão caiu", e)
        }
    }

    /** Um 200 que não é a nossa API pode ser a página de login de uma rede Wi-Fi. */
    private fun <T> ler(fn: () -> T): T = try {
        fn()
    } catch (e: JSONException) {
        throw SemConexao("o endereço respondeu, mas não é a nuvem", e)
    }

    private fun fazer(pedido: Request.Builder, vararg esperados: Int): Response {
        val r = try {
            credencial?.let { pedido.header("Authorization", it) }
            http.newCall(pedido.header("X-Conceito-CSRF", "1").build()).execute()
        } catch (e: Interrompido) {
            throw e
        } catch (e: ArquivoMudou) {
            throw e
        } catch (e: IOException) {
            throw SemConexao("não consegui falar com a nuvem", e)
        }
        if (r.code in esperados) return r
        r.use {
            val corpo = try { JSONObject(r.peekBody(64 shl 10).string()) } catch (_: Exception) { JSONObject() }
            val codigo = corpo.optString("code")
            // 5xx sem o nosso formato vem do nginx: a API nem foi ouvida. 3xx é outra página no caminho.
            if (r.code in 300..399 || r.code in 502..504) throw SemConexao("a nuvem não respondeu (${r.code})")
            throw Recusa(r.code, codigo.ifEmpty { "http_${r.code}" }, corpo.optString("message").ifEmpty { "a nuvem recusou (${r.code})" })
        }
    }

    // ---------- envio em pedaços (tus) ----------

    /**
     * Manda o arquivo, retomando depois de quedas. [aoCriar] recebe o endereço, para continuar numa
     * próxima vez; [seguir] é consultada a cada trecho, e `false` interrompe com [Interrompido].
     */
    fun enviar(arquivo: File, tamanho: Long, envio: Envio, aoCriar: (String) -> Unit, seguir: () -> Boolean, aoAndar: (Long) -> Unit = {}): Enviado {
        var endereco = envio.endereco
        repeat(3) {
            try {
                return enviarUmaVez(arquivo, tamanho, envio, endereco, aoCriar, seguir, aoAndar)
            } catch (_: Recomecar) {
                endereco = null
            }
        }
        throw SemConexao("a nuvem perdeu o envio mais de uma vez")
    }

    private fun enviarUmaVez(arquivo: File, tamanho: Long, envio: Envio, conhecido: String?, aoCriar: (String) -> Unit, seguir: () -> Boolean, aoAndar: (Long) -> Unit): Enviado {
        var posicao = -1L // desconhecida: pergunta ao servidor
        val endereco = conhecido ?: run {
            val (novo, pronto) = criar(tamanho, envio)
            if (pronto != null) return pronto
            aoCriar(novo!!)
            posicao = 0
            novo
        }
        var falhas = 0
        while (true) {
            if (!seguir()) throw Interrompido()
            try {
                if (posicao < 0) {
                    val (p, pronto) = consultar(endereco, tamanho)
                    if (pronto != null) return pronto
                    posicao = p
                }
                val (nova, pronto) = mandar(arquivo, tamanho, endereco, posicao, seguir)
                if (pronto != null) return pronto
                posicao = nova
                falhas = 0
                aoAndar(posicao)
            } catch (e: SemConexao) {
                posicao = -1
                if (++falhas >= 4) throw e
                Thread.sleep(pausa(falhas))
            }
        }
    }

    private fun criar(tamanho: Long, e: Envio): Pair<String?, Enviado?> {
        val campos = listOfNotNull(
            "espacoId" to e.destino.espacoId,
            e.destino.pastaId?.let { "pastaId" to it },
            "nome" to e.nome,
            "mtime" to maxOf(e.mtime, 0).toString(),
            "etag" to e.esperada,
        )
        // Um valor vazio vai só com o nome do campo, como manda o protocolo tus.
        val metadados = campos.joinToString(",") { (k, v) -> "$k ${Base64.getEncoder().encodeToString(v.toByteArray())}".trim() }
        val pedido = Request.Builder().url(base + ENVIOS).post(ByteArray(0).toRequestBody())
            .header("Tus-Resumable", "1.0.0")
            .header("Upload-Length", tamanho.toString())
            .header("Upload-Metadata", metadados)
        fazer(pedido, 201).use { r ->
            resultado(r)?.let { return null to it } // arquivo vazio termina na criação
            // Só o caminho: a senha nunca vai para outro servidor que o cabeçalho indicasse.
            val caminho = try { URI(r.header("Location").orEmpty()).path } catch (_: Exception) { null }
            if (caminho == null || !caminho.startsWith("$ENVIOS/")) throw SemConexao("resposta sem o endereço do envio")
            return caminho to null
        }
    }

    private fun consultar(endereco: String, tamanho: Long): Pair<Long, Enviado?> = interpretar {
        if (!endereco.startsWith("$ENVIOS/")) throw Recomecar()
        fazer(Request.Builder().url(base + endereco).head().header("Tus-Resumable", "1.0.0"), 200, 204).use { r ->
            resultado(r)?.let { return@interpretar 0L to it }
            val posicao = r.header("Upload-Offset")?.toLongOrNull()
            if (posicao == null || r.header("Upload-Length") != tamanho.toString() || posicao !in 0 until tamanho) throw Recomecar()
            posicao to null
        }
    }

    private fun mandar(arquivo: File, tamanho: Long, endereco: String, posicao: Long, seguir: () -> Boolean): Pair<Long, Enviado?> = interpretar {
        val corpo = Trecho(arquivo, posicao, minOf(pedaco, tamanho - posicao), seguir)
        val pedido = Request.Builder().url(base + endereco).patch(corpo)
            .header("Tus-Resumable", "1.0.0")
            .header("Upload-Offset", posicao.toString())
        fazer(pedido, 200, 204).use { r ->
            resultado(r)?.let { return@interpretar 0L to it }
            val nova = r.header("Upload-Offset")?.toLongOrNull()
            if (nova == null || nova <= posicao || nova >= tamanho) throw SemConexao("resposta inesperada ao envio")
            nova to null
        }
    }

    /** Separa o que se resolve esperando do que exige começar de novo. */
    private fun <T> interpretar(fn: () -> T): T = try {
        fn()
    } catch (e: Recusa) {
        when {
            e.status == 404 || e.status == 410 -> throw Recomecar()
            // 423: o servidor ainda finaliza, ou a conexão caída segura o envio. 409 sem o nosso código:
            // a posição não bate, e a próxima volta pergunta qual é.
            e.status == 423 || e.codigo == "http_409" -> throw SemConexao("o envio está ocupado", e)
            else -> throw e
        }
    }

    private fun resultado(r: Response): Enviado? =
        r.header("X-Conceito-Item")?.ifEmpty { null }?.let { Enviado(it, r.header("X-Conceito-Etag").orEmpty()) }

    private class Trecho(val arquivo: File, val inicio: Long, val tamanho: Long, val seguir: () -> Boolean) : RequestBody() {
        override fun contentType(): MediaType = "application/offset+octet-stream".toMediaType()
        override fun contentLength(): Long = tamanho
        // Repetir um pedaço sem perguntar a posição ao servidor o recusaria.
        override fun isOneShot(): Boolean = true
        override fun writeTo(sink: BufferedSink) {
            val f = try { RandomAccessFile(arquivo, "r") } catch (_: IOException) { throw ArquivoMudou("não consegui ler o arquivo") }
            f.use {
                try { f.seek(inicio) } catch (_: IOException) { throw ArquivoMudou("não consegui ler o arquivo") }
                val buffer = ByteArray(64 shl 10)
                var falta = tamanho
                while (falta > 0) {
                    if (!seguir()) throw Interrompido()
                    val n = try { f.read(buffer, 0, minOf(falta, buffer.size.toLong()).toInt()) } catch (_: IOException) { -1 }
                    if (n <= 0) throw ArquivoMudou("o arquivo mudou durante o envio")
                    sink.write(buffer, 0, n)
                    falta -= n
                }
            }
        }
    }

    private companion object {
        val JSON = "application/json".toMediaType()
    }
}

private fun JSONArray.objetos(): List<JSONObject> = (0 until length()).map { getJSONObject(it) }

/** A origem de um endereço digitado. Exige https, porque a senha vai em toda requisição. */
fun normalizarServidor(bruto: String): String {
    val s = bruto.trim().let { if ("://" in it) it else "https://$it" }
    val u = try { URI(s) } catch (_: Exception) { null }
    require(u != null && !u.host.isNullOrEmpty()) { "Endereço inválido" }
    require(u.userInfo == null) { "Não coloque usuário nem senha no endereço" }
    require(u.scheme.equals("https", true)) { "O endereço precisa começar com https://" }
    return "https://${u.host.lowercase()}" + if (u.port > 0) ":${u.port}" else ""
}
