package cloud.conceito.motor

import java.io.File
import java.util.concurrent.TimeUnit
import org.json.JSONObject
import org.junit.Assume.assumeTrue

/** A api de verdade, com banco e pasta descartáveis: a mesma dos testes do programa do Windows. */
object Servidor {
    private val raiz = generateSequence(File("").absoluteFile) { it.parentFile }.first { File(it, "sync/internal/servidorteste").isDirectory }
    private val pronto: JSONObject by lazy {
        val p = ProcessBuilder("node", File(raiz, "sync/internal/servidorteste/servidor.mjs").path)
            .redirectError(ProcessBuilder.Redirect.INHERIT).start()
        // Fechar a entrada dele apaga tudo.
        Runtime.getRuntime().addShutdownHook(Thread { p.outputStream.close(); p.waitFor(10, TimeUnit.SECONDS) })
        JSONObject(p.inputStream.bufferedReader().readLine() ?: error("o servidor de teste não subiu"))
    }
    /** Onde o serviço de backup anotaria o que fez. */
    val estadoDoBackup get() = File(pronto.getString("estado"))
    val raizDoProjeto get() = raiz
    val url: String get() = pronto.getString("url")
    val email: String get() = pronto.getJSONArray("contas").getJSONObject(0).getString("usuario")
    /** A sessão de quem já entrou no navegador. */
    val cookie: String get() = pronto.getJSONArray("contas").getJSONObject(0).getString("cookie")
    val senha: String get() = pronto.getJSONArray("contas").getJSONObject(0).getString("senha")

    /** No GitHub os testes com a api são obrigatórios; em outro lugar, só com a variável ligada. */
    fun exigir() = assumeTrue("defina TESTES_COM_API=1", System.getenv("TESTES_COM_API") == "1")
    fun nuvem(pedaco: Long = 8L shl 20) = Nuvem(url, Acesso(email, senha), pedaco) { 10 }
}

class Memoria(vararg pastas: Pasta) : Registro {
    val todas = pastas.toMutableList()
    val linhas = LinkedHashMap<Long, Arquivo>()
    override var geracao: String? = null
    override fun pastas() = todas.toList()
    override fun arquivos(pastaId: Long) = linhas.values.filter { it.pastaId == pastaId }
    override fun gravar(a: Arquivo): Arquivo {
        val b = if (a.id == 0L) a.copy(id = linhas.size + 1L) else a
        linhas[b.id] = b
        return b
    }
    override fun esquecerEnviados() {
        linhas.replaceAll { _, a -> if (a.estado == Estado.LIBERADO) a else a.copy(estado = Estado.PENDENTE, itemId = null, etag = null, enviadoEm = null) }
    }
    fun de(nome: String) = linhas.values.single { it.caminho == nome }
}
