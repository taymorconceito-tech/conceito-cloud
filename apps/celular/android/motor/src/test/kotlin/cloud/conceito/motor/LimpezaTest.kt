package cloud.conceito.motor

import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.util.Base64
import java.util.UUID
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Contra a api de verdade. Cada garantia tem um teste em que só ela falta, e nada pode ser apagado. */
class LimpezaTest {
    @get:Rule val tmp = TemporaryFolder()
    private lateinit var nuvem: Nuvem
    private lateinit var registro: Memoria
    private lateinit var foto: File
    private val hora = 3_600_000L
    private val dia = 24 * hora
    private val agora get() = System.currentTimeMillis()

    /** Uma foto enviada há 6 meses, com tudo em ordem para ser apagada. */
    @Before fun preparar() {
        Servidor.exigir()
        nuvem = Servidor.nuvem()
        val pessoal = nuvem.espacos().single { it.tipo == "pessoal" }.id
        registro = Memoria(Pasta(1, tmp.root.path, pessoal, "Celular/" + UUID.randomUUID(), true))
        foto = arquivo("viagem/foto.jpg", "uma foto")
        Remessa(nuvem, registro, { true }).rodar()
        enviadoHa(180 * dia)
        backupHa(2 * hora)
    }

    private fun arquivo(nome: String, conteudo: String) = File(tmp.root, nome).apply {
        parentFile!!.mkdirs()
        writeText(conteudo)
        setLastModified(agora - 2 * hora)
    }
    private fun enviadoHa(ms: Long) = registro.linhas.replaceAll { _, a -> a.copy(enviadoEm = agora - ms) }
    private fun backupHa(ms: Long?) {
        val quando = if (ms == null) 0 else (agora - ms) / 1000
        File(Servidor.estadoDoBackup, "inicio").writeText("$quando\n")
        File(Servidor.estadoDoBackup, "backup").writeText("$quando\n")
    }
    private fun limpar(meses: Int = 5, exigirBackup: Boolean = true, agora: () -> Long = System::currentTimeMillis) =
        Limpeza(nuvem, registro, exigirBackup, { true }, agora).rodar(meses)
    private fun ficou(r: Limpos) {
        assertEquals(0, r.apagados)
        assertTrue("apagou sem poder", foto.exists())
    }

    @Test fun `com tudo conferido apaga do celular e mantem na nuvem`() {
        assertEquals(Limpos(1, foto.length(), 0), limpar())
        assertFalse(foto.exists())
        val a = registro.de("viagem/foto.jpg")
        assertEquals(Estado.LIBERADO, a.estado)
        assertEquals(a.sha256, nuvem.item(a.itemId!!)!!.etag)
        // Continua resolvido: nem envia nem apaga de novo.
        assertEquals(Resultado(0, 0, 0), Remessa(nuvem, registro, { true }).rodar())
        assertEquals(Limpos(), limpar())
    }

    @Test fun `antes do prazo nao apaga`() {
        enviadoHa(140 * dia)
        ficou(limpar())
        assertEquals(1, limpar(meses = 4).apagados)
    }

    @Test fun `o que ainda nao foi enviado nunca e apagado`() {
        val nova = arquivo("nova.jpg", "nova")
        registro.gravar(Arquivo(0, 1, "nova.jpg", nova.length(), nova.lastModified(), enviadoEm = 1))
        assertEquals(1, limpar(meses = 0).apagados)
        assertTrue(nova.exists())
    }

    @Test fun `editado no celular nao apaga, nem com o mesmo tamanho e data`() {
        val data = foto.lastModified()
        foto.writeText("uma fota")
        foto.setLastModified(data)
        ficou(limpar())
        foto.writeText("outra coisa")
        ficou(limpar())
    }

    @Test fun `excluido na nuvem nao apaga`() {
        val c = URI(Servidor.url + "/api/v1/itens/" + registro.de("viagem/foto.jpg").itemId).toURL().openConnection() as HttpURLConnection
        c.requestMethod = "DELETE"
        c.setRequestProperty("X-Conceito-CSRF", "1")
        c.setRequestProperty("Authorization", "Basic " + Base64.getEncoder().encodeToString("${Servidor.email}:${Servidor.senha}".toByteArray()))
        assertEquals(204, c.responseCode)
        ficou(limpar())
    }

    @Test fun `sem backup em dia nao apaga, a nao ser que a pessoa dispense`() {
        backupHa(null)
        ficou(limpar())
        backupHa(50 * hora)
        ficou(limpar())
        assertEquals(1, limpar(exigirBackup = false).apagados)
    }

    @Test fun `enviado depois do ultimo backup espera o proximo`() {
        enviadoHa(hora)
        val r = limpar(meses = 0)
        ficou(r)
        assertEquals(1, r.mantidos)
        enviadoHa(3 * hora)
        assertEquals(1, limpar(meses = 0).apagados)
    }

    @Test fun `com o relogio errado nao apaga`() {
        enviadoHa(dia)
        ficou(limpar { System.currentTimeMillis() + 365 * dia })
    }

    @Test fun `nuvem restaurada de um backup nao apaga antes de conferir tudo`() {
        registro.geracao = "outra"
        ficou(limpar())
        assertEquals(Estado.PENDENTE, registro.de("viagem/foto.jpg").estado)
    }

    @Test fun `sem conexao nao apaga`() {
        val fora = Nuvem("http://127.0.0.1:1", Acesso("a@b.c", "x")) { 1 }
        assertThrows(SemConexao::class.java) { Limpeza(fora, registro, false, { true }).rodar(0) }
        assertTrue(foto.exists())
    }

    @Test fun `interrompida para na hora`() {
        assertThrows(Interrompido::class.java) { Limpeza(nuvem, registro, true, { false }).rodar(5) }
        assertTrue(foto.exists())
    }

    @Test fun `quem volta ao celular e conferido de novo e recomeca o prazo`() {
        limpar()
        arquivo("viagem/foto.jpg", "uma foto")
        assertEquals(Resultado(0, 1, 0), Remessa(nuvem, registro, { true }).rodar())
        ficou(limpar())
    }
}
