package cloud.conceito.motor

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class RegrasTest {
    private val parado = Aparelho(telaApagadaHaMs = 10 * 60_000, carregando = false, wifi = true, conectado = true)

    @Test fun `por padrao envia so parado e no Wi-Fi`() {
        val r = Regras()
        assertNull(impedimento(r, parado))
        assertNotNull(impedimento(r, parado.copy(telaApagadaHaMs = null)))
        assertNotNull(impedimento(r, parado.copy(telaApagadaHaMs = 60_000)))
        assertNotNull(impedimento(r, parado.copy(wifi = false)))
        assertNotNull(impedimento(r, parado.copy(conectado = false)))
    }

    @Test fun `as regras podem mudar`() {
        val emUso = parado.copy(telaApagadaHaMs = null, wifi = false)
        assertNull(impedimento(Regras(Quando.SEMPRE, soWifi = false), emUso))
        assertNotNull(impedimento(Regras(Quando.CARREGANDO, soWifi = false), emUso))
        assertNull(impedimento(Regras(Quando.CARREGANDO, soWifi = false), emUso.copy(carregando = true)))
    }

    @Test fun nomes() {
        assertEquals("a_b.jpg", nomeSeguro("a:b.jpg"))
        assertEquals("foto", nomeSeguro("foto. "))
        assertEquals("_CON.txt", nomeSeguro("CON.txt"))
        assertEquals("ção.jpg", nomeSeguro("ção.jpg"))
        assertEquals("IMG (2).jpg", nomeNumerado("IMG.jpg", 2))
        assertEquals("IMG.jpg", nomeNumerado("IMG.jpg", 1))
        val longo = nomeNumerado(nomeSeguro("😀".repeat(100) + ".jpg"), 3)
        assertTrue(longo.toByteArray().size <= 255)
        assertTrue(longo.endsWith(" (3).jpg"))
        assertFalse('�' in String(longo.toByteArray()))
        assertEquals(chaveDoNome("Foto.JPG"), chaveDoNome("foto.jpg"))
    }

    @Test fun `o que nao e enviado`() {
        for (n in listOf(".pending-123-IMG.jpg", ".trashed-1-a.jpg", ".nomedia", "a.tmp")) assertTrue(n, ignorado(n))
        assertFalse(ignorado("IMG_2026.jpg"))
        assertTrue(aindaGravando(950_000, 1_000_000))
        assertFalse(aindaGravando(900_000, 1_000_000))
        assertFalse(aindaGravando(2_000_000, 1_000_000))
    }

    @Test fun enderecos() {
        assertEquals("https://nuvem.exemplo.ts.net", normalizarServidor(" Nuvem.exemplo.ts.net/ "))
        for (ruim in listOf("http://nuvem.exemplo", "https://a:b@nuvem.exemplo", "", "ftp://x")) {
            assertThrows(ruim, IllegalArgumentException::class.java) { normalizarServidor(ruim) }
        }
        assertEquals(Destino("192.168.1.20", 22), lerDestino("ssh legion@192.168.1.20"))
        assertEquals(Destino("casa.exemplo.net", 2222), lerDestino("Casa.exemplo.net:2222"))
        for (ruim in listOf("", "a b", "-oProxy", "x:99999", "x:y")) {
            assertThrows(ruim, IllegalArgumentException::class.java) { lerDestino(ruim) }
        }
    }
}
