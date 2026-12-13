package cloud.conceito.motor

import java.io.IOException
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.net.URLDecoder
import java.net.URLEncoder
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64

data class Acesso(val email: String, val senha: String)

class LoginCancelado : IOException("O login foi cancelado")

/**
 * Abre a nuvem no navegador, onde a pessoa entra com o Google e escolhe a conta, e devolve uma senha de
 * app nova, só deste celular. É o mesmo caminho do programa do Windows (sync/internal/nuvem/navegador.go):
 * a volta chega numa porta só deste aparelho, e o código que vem nela só serve a quem tem o verificador.
 */
fun entrarPeloNavegador(
    nuvem: Nuvem,
    /** A origem como o navegador a vê. */
    base: String,
    nome: String,
    prazoMs: Long = 5 * 60_000,
    cancelado: () -> Boolean = { false },
    abrir: (String) -> Unit,
): Acesso {
    // Antes de abrir o navegador: com o endereço errado, o erro aparece no app.
    nuvem.conferirEndereco()
    val estado = sorteado()
    val verificador = sorteado()
    val desafio = Base64.getUrlEncoder().withoutPadding().encodeToString(MessageDigest.getInstance("SHA-256").digest(verificador.toByteArray()))
    ServerSocket(0, 8, InetAddress.getByName("127.0.0.1")).use { ouvinte ->
        ouvinte.soTimeout = 500
        val dados = listOf("porta" to ouvinte.localPort.toString(), "estado" to estado, "desafio" to desafio, "nome" to nome)
        abrir("$base/conectar-computador?" + dados.joinToString("&") { (k, v) -> k + "=" + URLEncoder.encode(v, "UTF-8") })
        val fim = System.nanoTime() + prazoMs * 1_000_000
        while (true) {
            if (cancelado()) throw LoginCancelado()
            if (System.nanoTime() > fim) throw SemConexao("O login no navegador não terminou. Tente de novo")
            val conexao = try { ouvinte.accept() } catch (_: SocketTimeoutException) { continue }
            val volta = try { conexao.use { atender(it, "127.0.0.1:${ouvinte.localPort}", estado) } } catch (_: IOException) { null } catch (_: IllegalArgumentException) { null } ?: continue
            if (volta.isEmpty()) throw LoginCancelado()
            return nuvem.trocar(volta, verificador)
        }
    }
}

private fun sorteado(): String =
    Base64.getUrlEncoder().withoutPadding().encodeToString(ByteArray(32).also { SecureRandom().nextBytes(it) })

/** O código; vazio se a pessoa cancelou; nulo se o pedido não é a nossa volta. */
private fun atender(s: Socket, maquina: String, estado: String): String? {
    s.soTimeout = 3000
    val entrada = s.getInputStream()
    val lido = StringBuilder()
    while (!lido.endsWith("\r\n\r\n")) {
        val b = entrada.read()
        if (b < 0 || lido.length > 16_384) return null
        lido.append(b.toChar())
    }
    val linhas = lido.split("\r\n")
    val (metodo, alvo) = linhas[0].split(' ').let { (it.getOrNull(0) ?: "") to (it.getOrNull(1) ?: "") }
    val host = linhas.drop(1).firstOrNull { it.startsWith("Host:", true) }?.substringAfter(':')?.trim()
    val consulta = alvo.substringAfter('?', "").split('&').associate { it.substringBefore('=') to URLDecoder.decode(it.substringAfter('=', ""), "UTF-8") }
    val codigo = consulta["codigo"].orEmpty()
    val cancelou = !consulta["cancelado"].isNullOrEmpty()
    val nossa = metodo == "GET" && host == maquina && alvo.substringBefore('?') == "/volta" && consulta["estado"] == estado && (codigo.isNotEmpty() || cancelou)
    val corpo = (if (nossa) PAGINA else "").toByteArray()
    val cabecalho = "HTTP/1.1 ${if (nossa) "200 OK" else "404 Not Found"}\r\nContent-Type: text/html; charset=utf-8\r\n" +
        "Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'\r\n" +
        "Referrer-Policy: no-referrer\r\nCache-Control: no-store\r\nContent-Length: ${corpo.size}\r\nConnection: close\r\n\r\n"
    try {
        s.getOutputStream().apply { write(cabecalho.toByteArray()); write(corpo); flush() }
    } catch (_: IOException) {
        // O navegador fechou antes: o código já chegou, e é ele que importa.
    }
    return if (!nossa) null else if (cancelou) "" else codigo
}

private const val PAGINA = """<!doctype html>
<html lang="pt-BR">
<meta name="viewport" content="width=device-width">
<title>Conceito Cloud</title>
<style>
:root { color-scheme: light dark }
body { max-width: 24rem; margin: 20vh auto; padding: 0 1.5rem; font: 16px/1.5 system-ui, sans-serif }
h1 { font-size: 1.5rem }
</style>
<h1>Volte ao app</h1>
<p>A Conceito Cloud continua de lá. Você já pode fechar esta página.</p>
</html>
"""
