package cloud.conceito.celular

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import cloud.conceito.motor.Arquivo
import cloud.conceito.motor.Estado
import cloud.conceito.motor.Pasta
import cloud.conceito.motor.Registro

class Banco private constructor(ctx: Context) : SQLiteOpenHelper(ctx, "envios.db", null, 2), Registro {
    override fun onConfigure(db: SQLiteDatabase) {
        db.setForeignKeyConstraintsEnabled(true)
        db.enableWriteAheadLogging()
    }

    override fun onCreate(db: SQLiteDatabase) {
        db.execSQL(
            """CREATE TABLE pastas (id INTEGER PRIMARY KEY AUTOINCREMENT, caminho TEXT NOT NULL UNIQUE,
               espaco_id TEXT NOT NULL, destino TEXT NOT NULL, subpastas INTEGER NOT NULL)""",
        )
        db.execSQL(
            """CREATE TABLE arquivos (id INTEGER PRIMARY KEY AUTOINCREMENT,
               pasta_id INTEGER NOT NULL REFERENCES pastas(id) ON DELETE CASCADE, caminho TEXT NOT NULL,
               tamanho INTEGER NOT NULL, mtime INTEGER NOT NULL, estado TEXT NOT NULL, sha256 TEXT, item_id TEXT,
               etag TEXT, enviado_em INTEGER, erro TEXT, envio TEXT, envio_nome TEXT, envio_esperada TEXT,
               liberado_em INTEGER, UNIQUE (pasta_id, caminho))""",
        )
        db.execSQL("CREATE INDEX arquivos_estado ON arquivos (estado, enviado_em)")
        db.execSQL("CREATE TABLE valores (nome TEXT PRIMARY KEY, valor TEXT)")
    }

    override fun onUpgrade(db: SQLiteDatabase, de: Int, para: Int) {
        if (de < 2) db.execSQL("ALTER TABLE arquivos ADD COLUMN liberado_em INTEGER")
    }

    override fun pastas(): List<Pasta> = readableDatabase.rawQuery("SELECT id, caminho, espaco_id, destino, subpastas FROM pastas ORDER BY id", null)
        .todos { Pasta(getLong(0), getString(1), getString(2), getString(3), getInt(4) == 1) }

    fun incluir(p: Pasta): Long = writableDatabase.insertOrThrow(
        "pastas", null,
        ContentValues().apply {
            put("caminho", p.caminho)
            put("espaco_id", p.espacoId)
            put("destino", p.destino)
            put("subpastas", if (p.subpastas) 1 else 0)
        },
    )

    /** Só esquece a pasta no app: os arquivos ficam no celular e na nuvem. */
    fun esquecer(pastaId: Long) {
        writableDatabase.delete("pastas", "id = ?", arrayOf(pastaId.toString()))
    }

    override fun arquivos(pastaId: Long): List<Arquivo> = ler("WHERE pasta_id = $pastaId")
    fun recentes(estado: Estado, quantos: Int): List<Arquivo> = ler("WHERE estado = '${estado.name}' ORDER BY coalesce(liberado_em, enviado_em, mtime) DESC LIMIT $quantos")
    fun contar(estado: Estado): Int =
        readableDatabase.rawQuery("SELECT count(*) FROM arquivos WHERE estado = ?", arrayOf(estado.name)).todos { getInt(0) }.first()

    fun tamanho(estado: Estado): Long =
        readableDatabase.rawQuery("SELECT coalesce(sum(tamanho), 0) FROM arquivos WHERE estado = ?", arrayOf(estado.name)).todos { getLong(0) }.first()

    private fun ler(resto: String): List<Arquivo> = readableDatabase.rawQuery(
        """SELECT id, pasta_id, caminho, tamanho, mtime, estado, sha256, item_id, etag, enviado_em, erro, envio,
           envio_nome, envio_esperada, liberado_em FROM arquivos $resto""",
        null,
    ).todos {
        Arquivo(
            getLong(0), getLong(1), getString(2), getLong(3), getLong(4), Estado.valueOf(getString(5)), texto(6), texto(7), texto(8),
            if (isNull(9)) null else getLong(9), texto(10), texto(11), texto(12), texto(13),
            if (isNull(14)) null else getLong(14),
        )
    }

    override fun gravar(a: Arquivo): Arquivo {
        val v = ContentValues().apply {
            put("pasta_id", a.pastaId)
            put("caminho", a.caminho)
            put("tamanho", a.tamanho)
            put("mtime", a.mtime)
            put("estado", a.estado.name)
            put("sha256", a.sha256)
            put("item_id", a.itemId)
            put("etag", a.etag)
            put("enviado_em", a.enviadoEm)
            put("erro", a.erro)
            put("envio", a.envio)
            put("envio_nome", a.envioNome)
            put("envio_esperada", a.envioEsperada)
            put("liberado_em", a.liberadoEm)
        }
        if (a.id == 0L) return a.copy(id = writableDatabase.insertOrThrow("arquivos", null, v))
        writableDatabase.update("arquivos", v, "id = ?", arrayOf(a.id.toString()))
        return a
    }

    override var geracao: String?
        get() = valor("geracao")
        set(v) = guardar("geracao", v)

    override fun esquecerEnviados() {
        writableDatabase.execSQL("UPDATE arquivos SET estado = 'PENDENTE', item_id = NULL, etag = NULL, enviado_em = NULL, envio = NULL WHERE estado <> 'LIBERADO'")
    }

    /** Outra conta ou outro servidor: o que se sabia não vale. As pastas apontam para espaços de lá. */
    fun limpar() {
        writableDatabase.execSQL("DELETE FROM pastas")
        writableDatabase.execSQL("DELETE FROM valores")
    }

    fun valor(nome: String): String? =
        readableDatabase.rawQuery("SELECT valor FROM valores WHERE nome = ?", arrayOf(nome)).todos { texto(0) }.firstOrNull()

    fun guardar(nome: String, valor: String?) {
        writableDatabase.execSQL("INSERT OR REPLACE INTO valores (nome, valor) VALUES (?, ?)", arrayOf<Any?>(nome, valor))
    }

    private fun Cursor.texto(i: Int): String? = if (isNull(i)) null else getString(i)
    private fun <T> Cursor.todos(fn: Cursor.() -> T): List<T> = use {
        val lista = ArrayList<T>(count)
        while (moveToNext()) lista += fn()
        lista
    }

    companion object {
        @Volatile private var unico: Banco? = null
        fun de(ctx: Context): Banco = unico ?: synchronized(this) { unico ?: Banco(ctx.applicationContext).also { unico = it } }
    }
}
