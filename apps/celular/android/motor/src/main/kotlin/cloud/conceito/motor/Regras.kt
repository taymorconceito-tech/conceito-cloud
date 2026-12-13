package cloud.conceito.motor

import java.text.Normalizer

/** Quando o envio automático pode acontecer. */
enum class Quando { PARADO, CARREGANDO, SEMPRE }

data class Regras(val quando: Quando = Quando.PARADO, val soWifi: Boolean = true)

/** Como o celular está agora. */
data class Aparelho(
    val telaApagadaHaMs: Long?, // nulo: está em uso
    val carregando: Boolean,
    val wifi: Boolean,
    val conectado: Boolean,
)

const val PARADO_DEPOIS_DE_MS = 5 * 60_000L

/** Por que não pode enviar agora; nulo se pode. */
fun impedimento(regras: Regras, a: Aparelho): String? = when {
    !a.conectado -> "sem internet"
    regras.soWifi && !a.wifi -> "esperando o Wi-Fi"
    regras.quando == Quando.PARADO && (a.telaApagadaHaMs ?: -1) < PARADO_DEPOIS_DE_MS -> "esperando o celular ficar parado"
    regras.quando == Quando.CARREGANDO && !a.carregando -> "esperando o carregador"
    else -> null
}

/** Ocultos e temporários: o Android usa `.pending-*` e `.trashed-*`. */
fun ignorado(nome: String): Boolean =
    nome.startsWith(".") || nome.endsWith(".tmp", true) || nome.endsWith(".crdownload", true)

/** Quem mudou há pouco ainda pode estar sendo gravado. Uma data no futuro não prende o arquivo para sempre. */
fun aindaGravando(mtime: Long, agora: Long): Boolean = mtime in (agora - 60_000)..agora

private val PROIBIDOS = Regex("[<>:\"/\\\\|?*\\u0000-\\u001f\\u007f]")
private val RESERVADOS = Regex("^(con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³])$", RegexOption.IGNORE_CASE)

/** Um nome que a nuvem aceita (apps/api/src/arquivos/nomes.ts), o mais parecido possível. */
fun nomeSeguro(bruto: String): String {
    var nome = Normalizer.normalize(bruto, Normalizer.Form.NFC).replace(PROIBIDOS, "_")
    nome = nome.trimEnd('.', ' ').ifEmpty { "_" }
    if (RESERVADOS.matches(nome.substringBefore('.').trimEnd())) nome = "_$nome"
    return encurtar(nome, "")
}

/** `Foto.jpg` -> `Foto (2).jpg`. */
fun nomeNumerado(nome: String, n: Int): String = if (n <= 1) nome else encurtar(nome, " ($n)")

/** Põe o sufixo antes da extensão, sem passar dos 255 bytes nem cortar um caractere ao meio. */
private fun encurtar(nome: String, sufixo: String): String {
    val ponto = nome.lastIndexOf('.').takeIf { it > 0 } ?: nome.length
    var base = nome.substring(0, ponto)
    var fim = sufixo + nome.substring(ponto)
    if (fim.toByteArray().size > 200) { // extensão absurda: trata como parte do nome
        base = nome
        fim = sufixo
    }
    while ((base + fim).toByteArray().size > 255) {
        base = base.substring(0, base.offsetByCodePoints(base.length, -1))
    }
    return base + fim
}

/** Para a nuvem, `Foto.JPG` e `foto.jpg` são o mesmo nome. */
fun chaveDoNome(nome: String): String =
    Normalizer.normalize(Normalizer.normalize(nome, Normalizer.Form.NFC).lowercase(), Normalizer.Form.NFC)
