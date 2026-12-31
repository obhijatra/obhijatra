// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import java.io.File
import java.sql.Connection
import java.sql.DriverManager
import java.sql.PreparedStatement
import java.sql.ResultSet
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.sqlite.SQLiteConfig

/**
 * SQLite on a PC, for tests. The files are not encrypted: what must be is checked on what the layer above
 * hands down. [fault] is asked before every statement and may throw, to play a full disk or a dying app.
 */
class JdbcDatabases(
    private val folder: File,
    private val dispatcher: CoroutineDispatcher = Dispatchers.Unconfined,
    var fault: (sql: String) -> Unit = {}
) : Databases {
    private val open = mutableMapOf<String, JdbcDatabase>()

    private val handedOut = AtomicLong()

    /** How many rows were handed out so far, which tells what something costs. */
    val rowsRead: Long get() = handedOut.get()

    init {
        // Drivers are also found by themselves, but only by whoever asks first: under Robolectric, which has a class
        // loader for each kind of phone, nobody else would find this one.
        Class.forName("org.sqlite.JDBC")
    }

    override fun open(name: String): Database = open.getOrPut(name) {
        folder.mkdirs()
        val settings = SQLiteConfig().apply { enforceForeignKeys(true) }.toProperties()
        val connection = DriverManager.getConnection("jdbc:sqlite:${File(folder, "$name.db")}", settings)
        connection.autoCommit = false
        JdbcDatabase(connection, dispatcher, { fault(it) }, { handedOut.incrementAndGet() }) { open.remove(name) }
    }

    override fun delete(name: String) {
        open.remove(name)?.connection?.close()
        File(folder, "$name.db").delete()
    }

    /** The app has died: its connections are gone, and nobody waited for what it was doing. */
    fun abandon() {
        open.values.toList().forEach { it.connection.close() }
        open.clear()
    }

    override fun names(): Set<String> =
        folder.list().orEmpty().filter { it.endsWith(".db") }.map { it.removeSuffix(".db") }.toSet()
}

private class JdbcDatabase(
    val connection: Connection,
    private val dispatcher: CoroutineDispatcher,
    private val fault: (String) -> Unit,
    private val rowRead: () -> Unit,
    private val closed: () -> Unit
) : Database {
    private val turn = Mutex()

    override suspend fun <T> read(work: (Reader) -> T): T = run(work)

    override suspend fun <T> write(work: (Writer) -> T): T = run(work)

    private suspend fun <T> run(work: (JdbcTransaction) -> T): T = turn.withLock {
        withContext(dispatcher) {
            val transaction = JdbcTransaction(connection, fault, rowRead)
            try {
                val result = work(transaction)
                fault("COMMIT")
                connection.commit()
                result
            } catch (e: Throwable) {
                connection.rollback()
                throw e
            } finally {
                transaction.over = true
            }
        }
    }

    override suspend fun close() = turn.withLock {
        connection.close()
        closed()
    }
}

private class JdbcTransaction(
    private val connection: Connection,
    private val fault: (String) -> Unit,
    private val rowRead: () -> Unit
) : Writer {
    var over = false
    private var scans = 0

    override fun <T> query(sql: String, vararg args: Any?, row: (Row) -> T): List<T> = buildList {
        scan(sql, *args) {
            add(row(it))
            true
        }
    }

    override fun scan(sql: String, vararg args: Any?, row: (Row) -> Boolean) {
        prepare(sql, args).use { statement ->
            statement.executeQuery().use { rows ->
                val current = JdbcRow(rows)
                scans++
                try {
                    var more = rows.next()
                    while (more) {
                        rowRead()
                        more = row(current) && rows.next()
                    }
                } finally {
                    scans--
                }
            }
        }
    }

    override fun execute(sql: String, vararg args: Any?): Int {
        check(scans == 0) { "Nothing can be written while a scan is under way" }
        return prepare(sql, args).use { it.executeUpdate() }
    }

    private fun prepare(sql: String, args: Array<out Any?>): PreparedStatement {
        check(!over) { "This transaction has ended" }
        fault(sql)
        return connection.prepareStatement(sql).also { statement ->
            args.forEachIndexed { i, value ->
                statement.setObject(i + 1, if (value is Boolean) (if (value) 1 else 0) else value)
            }
        }
    }
}

private class JdbcRow(private val rows: ResultSet) : Row {
    override fun isNull(column: Int): Boolean = rows.getObject(column + 1) == null

    override fun long(column: Int): Long = rows.getLong(column + 1)

    override fun double(column: Int): Double = rows.getDouble(column + 1)

    override fun text(column: Int): String = rows.getString(column + 1)

    override fun blob(column: Int): ByteArray = rows.getBytes(column + 1)
}
