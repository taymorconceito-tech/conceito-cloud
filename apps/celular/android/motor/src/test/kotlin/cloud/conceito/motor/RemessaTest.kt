package cloud.conceito.motor

import java.io.File
import java.util.UUID
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Contra a api de verdade. */
class RemessaTest {
    @get:Rule val tmp = TemporaryFolder()
    private lateinit var nuvem: Nuvem
    private lateinit var registro: Memoria
    private lateinit var destino: String
    private lateinit var pessoal: String
    private val antigo = System.currentTimeMillis() - 3_600_000

    @Before fun preparar() {
        Servidor.exigir()
        nuvem = Servidor.nuvem()
        pessoal = nuvem.espacos().single { it.tipo == "pessoal" }.id
        destino = "Celular/" + UUID.randomUUID()
        registro = Memoria(pasta())
    }

    @After fun conferirQueNadaFoiApagado() {
        if (!::registro.isInitialized) return
        for (a in registro.linhas.values) assertTrue("${a.caminho} sumiu do celular", File(tmp.root, a.caminho).exists())
    }

    private fun pasta(subpastas: Boolean = true) = Pasta(1, tmp.root.path, pessoal, destino, subpastas)
    private fun arquivo(nome: String, conteudo: ByteArray, data: Long = antigo) = File(tmp.root, nome).apply {
        parentFile!!.mkdirs()
        writeBytes(conteudo)
        setLastModified(data)
    }
    private fun rodar(n: Nuvem = nuvem, r: Registro = registro, seguir: () -> Boolean = { true }) = Remessa(n, r, seguir).rodar()
    private fun naNuvem(sub: String = ""): Map<String, Item> {
        var local = Local(pessoal, null)
        for (p in (destino + sub).split('/')) local = Local(pessoal, nuvem.listar(local).single { it.nome == p }.id)
        return nuvem.listar(local).associateBy { it.nome }
    }

    @Test fun `envia o que e novo e nao repete`() {
        arquivo("IMG_1.jpg", "um".toByteArray())
        arquivo("vazio.txt", ByteArray(0))
        arquivo("viagem/praia/a-b.jpg", "praia".toByteArray())
        arquivo(".pending-9-x.jpg", "parcial".toByteArray())
        arquivo("gravando.mp4", "agora".toByteArray(), System.currentTimeMillis())
        assertEquals(Resultado(3, 0, 0), rodar())
        assertEquals(setOf("IMG_1.jpg", "vazio.txt", "viagem"), naNuvem().keys)
        assertEquals(setOf("a-b.jpg"), naNuvem("/viagem/praia").keys)
        assertNotNull(registro.de("IMG_1.jpg").enviadoEm)
        assertEquals(naNuvem().getValue("IMG_1.jpg").etag, registro.de("IMG_1.jpg").etag)
        assertEquals(Resultado(0, 0, 0), rodar())
    }

    @Test fun `sem subpastas so o primeiro nivel`() {
        registro.todas[0] = pasta(subpastas = false)
        arquivo("a.jpg", "a".toByteArray())
        arquivo("Sent/b.jpg", "b".toByteArray())
        assertEquals(1, rodar().enviados)
    }

    @Test fun `app reinstalado reconhece o que ja esta la`() {
        arquivo("a.jpg", "a".toByteArray())
        rodar()
        registro = Memoria(pasta())
        assertEquals(Resultado(0, 1, 0), rodar())
        assertEquals(1, naNuvem().size)
        assertEquals(Estado.ENVIADO, registro.de("a.jpg").estado)
    }

    @Test fun `outro arquivo com o mesmo nome nao e substituido`() {
        arquivo("a.jpg", "de outro celular".toByteArray())
        rodar()
        arquivo("a.jpg", "deste".toByteArray())
        registro = Memoria(pasta())
        assertEquals(1, rodar().enviados)
        assertEquals(setOf("a.jpg", "a (2).jpg"), naNuvem().keys)
    }

    @Test fun `editado depois de enviado vira versao`() {
        arquivo("a.jpg", "antes".toByteArray())
        rodar()
        val id = naNuvem().getValue("a.jpg").id
        arquivo("a.jpg", "depois".toByteArray(), antigo + 60_000)
        assertEquals(1, rodar().enviados)
        assertEquals(id, naNuvem().getValue("a.jpg").id)
        assertEquals(1, naNuvem().size)
    }

    @Test fun `so a data mudou nao reenvia`() {
        arquivo("a.jpg", "a".toByteArray()).let { rodar(); it.setLastModified(antigo + 90_000) }
        assertEquals(Resultado(0, 1, 0), rodar())
    }

    @Test fun `interrompido continua de onde parou`() {
        val conteudo = ByteArray(5 shl 20) { (it * 31).toByte() }
        arquivo("video.mp4", conteudo)
        val aosPedacos = Servidor.nuvem(pedaco = 1L shl 20)
        var andou = 0L
        assertThrows(Interrompido::class.java) {
            Remessa(aosPedacos, registro, { andou < 2 shl 20 }, { it?.let { a -> andou = maxOf(andou, a.feito) } }).rodar()
        }
        val endereco = registro.de("video.mp4").envio
        assertNotNull(endereco)
        var primeiro = -1L
        Remessa(aosPedacos, registro, { true }, { a -> if (a != null && a.feito > 0 && primeiro < 0) primeiro = a.feito }).rodar()
        assertTrue("recomeçou do zero: $primeiro", primeiro > 2 shl 20)
        assertEquals(Estado.ENVIADO, registro.de("video.mp4").estado)
        assertNull(registro.de("video.mp4").envio)
        assertEquals(registro.de("video.mp4").sha256, naNuvem().getValue("video.mp4").etag)
    }

    @Test fun `senha errada para tudo`() {
        arquivo("a.jpg", "a".toByteArray())
        val errada = Nuvem(Servidor.url, Acesso("ninguem@exemplo.com", "00000000-x")) { 1 }
        val e = assertThrows(Recusa::class.java) { rodar(errada) }
        assertEquals(401, e.status)
    }

    @Test fun `sem conexao nao conclui nada`() {
        arquivo("a.jpg", "a".toByteArray())
        rodar()
        assertThrows(SemConexao::class.java) { rodar(Nuvem("http://127.0.0.1:1", Acesso("a@b.c", "x")) { 1 }) }
        assertEquals(Estado.ENVIADO, registro.de("a.jpg").estado)
    }

    @Test fun `nuvem restaurada de um backup e conferida de novo`() {
        arquivo("a.jpg", "a".toByteArray())
        rodar()
        registro.geracao = "outra"
        assertEquals(Resultado(0, 1, 0), rodar())
        assertEquals(Estado.ENVIADO, registro.de("a.jpg").estado)
    }
}
