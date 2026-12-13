package cloud.conceito.motor

/** Uma pasta do celular e para onde ela vai. */
data class Pasta(
    val id: Long,
    val caminho: String,
    val espacoId: String,
    /** Dentro do espaço, com `/`. Vazio: a raiz. */
    val destino: String,
    val subpastas: Boolean,
)

enum class Estado { PENDENTE, ENVIADO, ERRO }

/** O que se sabe de um arquivo do celular. O app nunca o altera nem apaga. */
data class Arquivo(
    val id: Long,
    val pastaId: Long,
    /** Relativo à pasta, com `/`. */
    val caminho: String,
    val tamanho: Long,
    val mtime: Long,
    val estado: Estado = Estado.PENDENTE,
    val sha256: String? = null,
    val itemId: String? = null,
    val etag: String? = null,
    val enviadoEm: Long? = null,
    val erro: String? = null,
    /** Envio pela metade: endereço, nome usado e ETag esperada. */
    val envio: String? = null,
    val envioNome: String? = null,
    val envioEsperada: String? = null,
)

/** Onde o estado fica guardado: SQLite no celular, memória nos testes. */
interface Registro {
    fun pastas(): List<Pasta>
    fun arquivos(pastaId: Long): List<Arquivo>
    /** Grava e devolve com o id preenchido, se era novo (id 0). */
    fun gravar(a: Arquivo): Arquivo
    var geracao: String?
    /** A nuvem voltou no tempo: tudo precisa ser conferido de novo. */
    fun esquecerEnviados()
}
