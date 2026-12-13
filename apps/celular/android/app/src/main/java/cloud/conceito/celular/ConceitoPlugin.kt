package cloud.conceito.celular

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.PowerManager
import android.provider.Settings
import cloud.conceito.motor.Arquivo
import cloud.conceito.motor.Estado
import cloud.conceito.motor.NaoAutorizado
import cloud.conceito.motor.Pasta
import cloud.conceito.motor.Quando
import cloud.conceito.motor.Recusa
import cloud.conceito.motor.Regras
import cloud.conceito.motor.Tunel
import cloud.conceito.motor.ignorado
import cloud.conceito.motor.lerDestino
import cloud.conceito.motor.normalizarServidor
import com.getcapacitor.JSArray
import com.getcapacitor.JSObject
import com.getcapacitor.Plugin
import com.getcapacitor.PluginCall
import com.getcapacitor.PluginMethod
import com.getcapacitor.annotation.CapacitorPlugin
import java.io.File
import java.util.concurrent.Executors

/** A ponte entre as telas (apps/celular/src/ponte.ts) e o Android. */
@CapacitorPlugin(name = "Conceito")
class ConceitoPlugin : Plugin() {
    private val fila = Executors.newSingleThreadExecutor()
    private val cofre by lazy { Cofre(context) }
    private val banco by lazy { Banco.de(context) }
    private val raiz get() = Environment.getExternalStorageDirectory()

    private class Falha(val codigo: String, mensagem: String, val dados: JSObject? = null) : Exception(mensagem)

    /** Fora da tela: rede e disco não podem travá-la. */
    private fun fazer(call: PluginCall, fn: () -> JSObject?) = fila.execute {
        try {
            val r = fn()
            if (r == null) call.resolve() else call.resolve(r)
        } catch (e: Falha) {
            call.reject(e.message, e.codigo, null, e.dados)
        } catch (e: Recusa) {
            call.reject(if (e.status == 401) "E-mail ou senha de app incorretos" else e.message, e.codigo)
        } catch (e: Exception) {
            call.reject(e.message ?: "Algo deu errado", "erro")
        }
    }

    private fun PluginCall.texto(nome: String): String = getString(nome)?.trim().orEmpty().ifEmpty { throw Falha("dados", "Preencha todos os campos") }

    @PluginMethod
    fun estado(call: PluginCall) = fazer(call) {
        val c = cofre.conta
        val r = cofre.regras
        JSObject().apply {
            put("conta", c?.let { JSObject().put("modo", it.modo).put("servidor", it.servidor).put("email", it.email) })
            put("bloqueio", cofre.bloqueio)
            put("regras", JSObject().put("quando", r.quando.name.lowercase()).put("soWifi", r.soWifi))
            put("permissoes", permissoes())
            put("wifi", comoEsta(context).wifi)
            put("pastas", JSArray(banco.pastas().map { JSObject().put("id", it.id).put("caminho", curto(it.caminho)).put("destino", it.destino).put("subpastas", it.subpastas) }))
            put("enviados", banco.contar(Estado.ENVIADO))
            put("pendentes", banco.contar(Estado.PENDENTE))
            put("erros", banco.contar(Estado.ERRO))
            put("situacao", banco.valor("situacao"))
            put("situacaoEm", banco.valor("situacao_em")?.toLongOrNull())
            put("andamento", EnvioWorker.andamento?.let { JSObject().put("nome", it.nome).put("feito", it.feito).put("total", it.total).put("faltam", it.faltam) })
        }
    }

    private fun curto(caminho: String) = caminho.removePrefix(raiz.path).trimStart('/')

    // ---------- conta ----------

    @PluginMethod
    fun entrar(call: PluginCall) = fazer(call) {
        val modo = call.texto("modo")
        val servidor = call.texto("servidor").let { if (modo == "ssh") lerDestino(it).toString() else normalizarServidor(it) }
        val nova = Conta(modo, servidor, call.texto("email").lowercase(), call.texto("senha"))
        val anterior = cofre.conta
        val (quem, espacos) = try {
            Ligacao.abrir(cofre, nova).use { it.nuvem.quem() to it.nuvem.espacos() }
        } catch (_: NaoAutorizado) {
            val comando = Tunel.comando("${Build.MANUFACTURER}-${Build.MODEL}", cofre.chave().publica, cofre.identidade(servidor))
            throw Falha("nao_autorizado", "O servidor ainda não autorizou este celular", JSObject().put("comando", comando))
        }
        val conta = nova.copy(email = quem.email)
        val antes = banco.valor("pessoal")
        val pessoal = espacos.first { it.tipo == "pessoal" }.id
        // O id do espaço pessoal diz de quem é a conta, e em que nuvem, mesmo por outro endereço.
        if (antes != null && antes != pessoal) banco.limpar()
        banco.guardar("pessoal", pessoal)
        cofre.conta = conta
        cofre.bloqueio = null
        if (anterior == null) EnvioWorker.agendar(context)
        JSObject().put("nome", quem.nome)
    }

    @PluginMethod
    fun sair(call: PluginCall) = fazer(call) {
        cofre.conta = null
        cofre.bloqueio = null
        null
    }

    // ---------- pastas ----------

    /** Subpastas de um lugar do armazenamento, para a pessoa escolher. */
    @PluginMethod
    fun listarPastas(call: PluginCall) = fazer(call) {
        val dir = dentro(call.getString("caminho").orEmpty())
        val filhos = dir.listFiles() ?: throw Falha("sem_permissao", "Não consegui abrir esta pasta. Confira a permissão de acesso aos arquivos")
        JSObject()
            .put("arquivos", filhos.count { it.isFile && !ignorado(it.name) })
            .put("pastas", JSArray(filhos.filter { it.isDirectory && !ignorado(it.name) }.map { it.name }.sortedBy { it.lowercase() }))
    }

    private fun dentro(caminho: String): File {
        val f = File(raiz, caminho).canonicalFile
        val base = raiz.canonicalFile
        if (f != base && !f.path.startsWith(base.path + "/")) throw Falha("dados", "Pasta inválida")
        return f
    }

    @PluginMethod
    fun espacos(call: PluginCall) = fazer(call) {
        val conta = cofre.conta ?: throw Falha("sem_conta", "Entre primeiro")
        val lista = Ligacao.abrir(cofre, conta).use { it.nuvem.espacos() }
        JSObject().put("espacos", JSArray(lista.map { JSObject().put("id", it.id).put("tipo", it.tipo).put("nome", it.nome) }))
    }

    @PluginMethod
    fun incluirPasta(call: PluginCall) = fazer(call) {
        val dir = dentro(call.texto("caminho"))
        if (dir == raiz.canonicalFile) throw Falha("dados", "Escolha uma pasta, e não o armazenamento inteiro")
        if (!dir.isDirectory) throw Falha("dados", "Esta pasta não existe neste celular")
        val subpastas = call.getBoolean("subpastas", false) == true
        // O mesmo arquivo iria duas vezes para a nuvem.
        for (p in banco.pastas()) {
            val repetida = p.caminho == dir.path || p.subpastas && dir.path.startsWith(p.caminho + "/") || subpastas && p.caminho.startsWith(dir.path + "/")
            if (repetida) throw Falha("repetida", "Esta pasta já está incluída em ${curto(p.caminho)}")
        }
        banco.incluir(Pasta(0, dir.path, call.texto("espacoId"), call.texto("destino").trim('/'), subpastas))
        null
    }

    @PluginMethod
    fun esquecerPasta(call: PluginCall) = fazer(call) {
        banco.esquecer(call.data.optLong("id"))
        null
    }

    // ---------- envio ----------

    @PluginMethod
    fun definirRegras(call: PluginCall) = fazer(call) {
        val quando = Quando.entries.find { it.name.equals(call.getString("quando"), true) } ?: throw Falha("dados", "Regra inválida")
        cofre.regras = Regras(quando, call.getBoolean("soWifi", true) == true)
        null
    }

    @PluginMethod
    fun enviarAgora(call: PluginCall) = fazer(call) {
        EnvioWorker.agora(context, call.getBoolean("dadosMoveis", false) == true)
        null
    }

    @PluginMethod
    fun historico(call: PluginCall) = fazer(call) {
        fun lista(l: List<Arquivo>) = JSArray(l.map { JSObject().put("caminho", it.caminho).put("enviadoEm", it.enviadoEm).put("erro", it.erro) })
        JSObject().put("enviados", lista(banco.recentes(Estado.ENVIADO, 100))).put("erros", lista(banco.recentes(Estado.ERRO, 100)))
    }

    // ---------- permissões ----------

    private fun tem(permissao: String) = context.checkSelfPermission(permissao) == PackageManager.PERMISSION_GRANTED

    private fun permissoes() = JSObject()
        .put("arquivos", if (Build.VERSION.SDK_INT >= 30) Environment.isExternalStorageManager() else tem(Manifest.permission.READ_EXTERNAL_STORAGE))
        .put("localizacao", Build.VERSION.SDK_INT < 29 || tem(Manifest.permission.ACCESS_MEDIA_LOCATION))
        .put("avisos", Build.VERSION.SDK_INT < 33 || tem(Manifest.permission.POST_NOTIFICATIONS))
        .put("bateria", context.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(context.packageName))

    /** Abre o pedido do Android. A resposta aparece em `estado`, quando a pessoa volta. */
    @PluginMethod
    fun pedirPermissao(call: PluginCall) {
        val app = Uri.parse("package:${context.packageName}")
        when (call.getString("qual")) {
            "arquivos" ->
                if (Build.VERSION.SDK_INT >= 30) abrir(Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, app))
                else activity.requestPermissions(arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE), 1)
            "localizacao" ->
                if (Build.VERSION.SDK_INT >= 33) activity.requestPermissions(arrayOf(Manifest.permission.READ_MEDIA_IMAGES, Manifest.permission.ACCESS_MEDIA_LOCATION), 2)
                else if (Build.VERSION.SDK_INT >= 29) activity.requestPermissions(arrayOf(Manifest.permission.ACCESS_MEDIA_LOCATION), 2)
            "avisos" -> if (Build.VERSION.SDK_INT >= 33) activity.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 3)
            "bateria" -> abrir(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, app))
        }
        call.resolve()
    }

    private fun abrir(i: Intent) {
        try {
            activity.startActivity(i)
        } catch (_: android.content.ActivityNotFoundException) {
            activity.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${context.packageName}")))
        }
    }
}
