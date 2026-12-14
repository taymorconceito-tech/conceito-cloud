package cloud.conceito.motor

import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.ServerSocket
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import kotlin.concurrent.thread
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Before
import org.junit.Test

/** O login pelo navegador contra a api de verdade; aqui o teste faz o papel do navegador. */
class NavegadorTest {
    @Before fun preparar() = Servidor.exigir()

    private fun ler(url: String): Map<String, String> = URI(url).rawQuery.split('&').associate { it.substringBefore('=') to URLDecoder.decode(it.substringAfter('='), "UTF-8") }
    private fun volta(d: Map<String, String>, consulta: String): Int =
        (URI("http://127.0.0.1:${d["porta"]}/volta?$consulta").toURL().openConnection() as HttpURLConnection).responseCode

    private fun autorizar(d: Map<String, String>): String {
        val c = URI(Servidor.url + "/api/v1/auth/computador").toURL().openConnection() as HttpURLConnection
        c.requestMethod = "POST"
        c.doOutput = true
        c.setRequestProperty("Content-Type", "application/json")
        c.setRequestProperty("X-Conceito-CSRF", "1")
        c.setRequestProperty("Cookie", Servidor.cookie)
        c.outputStream.use { it.write(JSONObject().put("nome", d["nome"]).put("desafio", d["desafio"]).toString().toByteArray()) }
        return JSONObject(c.inputStream.bufferedReader().readText()).getString("codigo")
    }

    @Test fun `entra e recebe uma senha que funciona`() {
        val acesso = entrarPeloNavegador(Nuvem(Servidor.url, null), "http://localhost:1", "OnePlus") { url ->
            thread {
                val d = ler(url)
                assertEquals(404, volta(d, "codigo=x&estado=errado"))
                volta(d, "codigo=" + URLEncoder.encode(autorizar(d), "UTF-8") + "&estado=" + d["estado"])
            }
        }
        assertEquals(Servidor.email, acesso.email)
        assertEquals(Servidor.email, Nuvem(Servidor.url, acesso).quem().email)
    }

    @Test fun `cancelar no navegador ou no app`() {
        assertThrows(LoginCancelado::class.java) {
            entrarPeloNavegador(Nuvem(Servidor.url, null), "http://localhost:1", "x") { url -> thread { ler(url).let { volta(it, "cancelado=1&estado=" + it["estado"]) } } }
        }
        assertThrows(LoginCancelado::class.java) {
            entrarPeloNavegador(Nuvem(Servidor.url, null), "http://localhost:1", "x", cancelado = { true }) {}
        }
    }

    @Test fun `codigo inventado nao entra`() {
        assertThrows(Recusa::class.java) {
            entrarPeloNavegador(Nuvem(Servidor.url, null), "http://localhost:1", "x") { url -> thread { ler(url).let { volta(it, "codigo=inventado&estado=" + it["estado"]) } } }
        }
    }

    @Test fun `outro site que pede senha nao passa pela nuvem`() {
        ServerSocket(0, 1, InetAddress.getByName("127.0.0.1")).use { site ->
            thread {
                site.accept().use { c ->
                    val pedido = c.getInputStream().bufferedReader()
                    while (!pedido.readLine().isNullOrEmpty()) Unit
                    c.getOutputStream().write("HTTP/1.1 401 Unauthorized\r\nContent-Length: 0\r\nConnection: close\r\n\r\n".toByteArray())
                }
            }
            assertThrows(SemConexao::class.java) { Nuvem("http://127.0.0.1:${site.localPort}", null).conferirEndereco() }
        }
    }
}
