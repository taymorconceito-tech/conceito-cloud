package cloud.conceito.motor

import java.net.Socket
import java.net.URI
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/** Contra um servidor SSH de verdade, num contêiner, com o scripts/acesso-ssh.sh. */
class TunelTest {
    private fun rodar(vararg c: String): String {
        val p = ProcessBuilder(*c).redirectErrorStream(true).start()
        val s = p.inputStream.bufferedReader().readText().trim()
        check(p.waitFor() == 0) { "${c.joinToString(" ")}: $s" }
        return s
    }

    @Test fun `autorizar e chegar a nuvem`() {
        Servidor.exigir()
        val raiz = Servidor.raizDoProjeto.path
        rodar("docker", "build", "-q", "-t", "conceito-ssh-teste", "-f", "$raiz/deploy/ssh/Dockerfile.teste", "$raiz/deploy/ssh")
        val id = rodar("docker", "run", "-d", "--rm", "--init", "-p", "127.0.0.1::22", "-v", "$raiz/scripts:/scripts:ro", "conceito-ssh-teste").lines().last()
        try {
            val destino = lerDestino(rodar("docker", "port", id, "22").lines().first())
            for (i in 1..100) {
                val ok = try { Socket(destino.maquina, destino.porta).use { it.soTimeout = 1000; it.getInputStream().read() == 'S'.code } } catch (_: Exception) { false }
                if (ok) break
                Thread.sleep(100)
            }
            val chave = Tunel.gerarChave()
            var vista: String? = null
            assertThrows(NaoAutorizado::class.java) { Tunel.abrir(destino, chave.privada, null) { vista = it } }
            assertNotNull(vista)

            val comando = Tunel.comando("OnePlus do Zé", chave.publica, vista)
            assertTrue(comando, "OnePlus-do-Z" in comando && "SHA256:" in comando)
            rodar("docker", "exec", id, "bash", "-c", comando.removePrefix("sudo "))
            Thread.sleep(1500)

            Tunel.abrir(destino, chave.privada, vista) {}.use { t ->
                assertEquals("NUVEM", URI(t.base + "/health/").toURL().readText().trim())
            }
            val outra = "ssh-ed25519 " + "A".repeat(68)
            assertThrows(ServidorMudou::class.java) { Tunel.abrir(destino, chave.privada, outra) {} }
        } finally {
            rodar("docker", "rm", "-f", id)
        }
    }
}
