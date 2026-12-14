package cloud.conceito.motor

import java.io.File
import java.time.Instant
import java.time.ZoneOffset

/** Quando apagar do celular o que já está na nuvem. Vem desligada: só a pessoa liga. */
data class RegraDeLimpeza(
    /** Depois de quantos meses do envio. Nulo: nunca. */
    val meses: Int? = null,
    /** Só apagar o que já entrou num backup da nuvem. */
    val exigirBackup: Boolean = true,
)

const val MESES_PADRAO = 5

/** O último backup da nuvem, e o relógio dela. */
data class Backup(val emDia: Boolean, val inicio: Long?, val agora: Long)

data class Limpos(
    val apagados: Int = 0,
    val bytes: Long = 0,
    /** Já era hora, mas faltou alguma garantia. */
    val mantidos: Int = 0,
    /** Por que nada pôde ser apagado nesta rodada. */
    val motivo: String? = null,
)

/** Tolerância entre o relógio do celular e o da nuvem. */
private const val FOLGA_MS = 10 * 60_000L

/** O envio confirmado até este instante já completou o prazo. */
fun vencidoAte(meses: Int, agora: Long): Long =
    Instant.ofEpochMilli(agora).atOffset(ZoneOffset.UTC).minusMonths(meses.toLong()).toInstant().toEpochMilli()

/**
 * Apaga do celular o que já está na nuvem. É o único lugar do app que apaga alguma coisa, e na dúvida
 * não apaga: cada arquivo é conferido na hora, no celular e na nuvem. Nunca apaga nada da nuvem.
 */
class Limpeza(
    private val nuvem: Nuvem,
    private val registro: Registro,
    private val exigirBackup: Boolean,
    private val seguir: () -> Boolean,
    private val agora: () -> Long = System::currentTimeMillis,
) {
    /** Com [meses] zero, tudo o que já foi enviado. */
    fun rodar(meses: Int): Limpos {
        require(meses >= 0)
        conferirGeracao(nuvem, registro)
        val backup = nuvem.backup() ?: return Limpos(motivo = "a nuvem precisa ser atualizada para o app poder apagar")
        // Um relógio adiantado faria tudo parecer vencido.
        if (backup.agora - agora() !in -FOLGA_MS..FOLGA_MS) return Limpos(motivo = "o relógio do celular está diferente do da nuvem")
        if (exigirBackup && (!backup.emDia || backup.inicio == null)) return Limpos(motivo = "a nuvem está sem backup em dia")

        val limite = vencidoAte(meses, agora())
        var apagados = 0
        var bytes = 0L
        var mantidos = 0
        for (pasta in registro.pastas()) {
            for (a in registro.arquivos(pasta.id)) {
                if (a.estado != Estado.ENVIADO || a.enviadoEm == null || a.enviadoEm > limite) continue
                if (!seguir()) throw Interrompido()
                val f = File(pasta.caminho, a.caminho)
                if (!f.exists()) continue
                val noBackup = !exigirBackup || a.enviadoEm + FOLGA_MS < backup.inicio!!
                if (noBackup && igualNaNuvem(a) && igualNoCelular(pasta, f, a) && f.delete()) {
                    registro.gravar(a.copy(estado = Estado.LIBERADO, liberadoEm = agora()))
                    apagados++
                    bytes += a.tamanho
                } else {
                    mantidos++
                }
            }
        }
        return Limpos(apagados, bytes, mantidos)
    }

    /** Pergunta agora à nuvem. Na lixeira, excluído ou editado por lá: fica no celular. */
    private fun igualNaNuvem(a: Arquivo): Boolean {
        val item = nuvem.item(a.itemId ?: return false) ?: return false
        return !item.pasta && a.sha256 != null && item.etag == a.sha256
    }

    /** O arquivo é ainda o mesmo que foi enviado, lido por inteiro outra vez. */
    private fun igualNoCelular(pasta: Pasta, f: File, a: Arquivo): Boolean {
        fun intacto() = f.isFile && f.length() == a.tamanho && f.lastModified() == a.mtime
        // Um atalho poderia levar para fora da pasta escolhida.
        if (f.canonicalFile != File(File(pasta.caminho).canonicalFile, a.caminho)) return false
        if (!intacto()) return false
        val sha = try { somar(f, seguir) } catch (_: ArquivoMudou) { return false }
        return sha == a.sha256 && intacto()
    }
}
