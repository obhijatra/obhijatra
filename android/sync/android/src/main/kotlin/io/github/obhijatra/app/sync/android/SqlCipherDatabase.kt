// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.database.Cursor
import android.database.sqlite.SQLiteException
import io.github.obhijatra.app.sync.device.phone.Database
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.Row
import io.github.obhijatra.app.sync.device.phone.Writer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext
import net.zetetic.database.sqlcipher.SQLiteDatabase

/** One database, opened by [connect] when it is first used. */
internal class SqlCipherDatabase(private val connect: () -> SQLiteDatabase, private val faults: Faults) : Database {
    private val oneAtATime = Dispatchers.IO.limitedParallelism(1)
    private var connection: SQLiteDatabase? = null

    /** True once the file is closed for good. Only then may another object open it. */
    @Volatile
    var closed = false
        private set

    override suspend fun <T> read(work: (Reader) -> T): T = withContext(oneAtATime) { transaction(work) }

    override suspend fun <T> write(work: (Writer) -> T): T = withContext(oneAtATime) { transaction(work) }

    override suspend fun close() = withContext(oneAtATime + NonCancellable) { shut() }

    /** Blocks until a transaction that is under way has ended. Later ones are refused. */
    @Synchronized
    fun shut() {
        disconnect()
        closed = true
    }

    @Synchronized
    private fun <T> transaction(work: (Writer) -> T): T {
        check(!closed) { "This database has been closed" }
        try {
            return transaction(connection ?: connect().also { connection = it }, work)
        } catch (e: SQLiteException) {
            val fault = faults.of(e)
            // Opening the file anew next time helps when the disk failed for a moment only.
            if (fault is PhoneFault && fault.code == PhoneFault.Code.STORAGE_UNAVAILABLE) disconnect()
            throw fault
        }
    }

    private fun <T> transaction(db: SQLiteDatabase, work: (Writer) -> T): T {
        db.beginTransactionNonExclusive()
        val transaction = Transaction(db)
        val result = try {
            work(transaction).also { db.setTransactionSuccessful() }
        } catch (e: Throwable) {
            try {
                db.endTransaction()
            } catch (again: SQLiteException) {
                // After a full disk, for example, SQLite has undone everything already and says so.
                e.addSuppressed(again)
            }
            throw e
        } finally {
            transaction.over = true
        }
        db.endTransaction()
        return result
    }

    private fun disconnect() {
        connection?.close()
        connection = null
    }
}

private class Transaction(private val db: SQLiteDatabase) : Writer {
    var over = false
    private var scans = 0

    override fun <T> query(sql: String, vararg args: Any?, row: (Row) -> T): List<T> =
        cursor(sql, args.asList()).use { cursor ->
            val current = CursorRow(cursor)
            List(cursor.count) {
                cursor.moveToNext()
                row(current)
            }
        }

    override fun scan(sql: String, vararg args: Any?, row: (Row) -> Boolean) {
        scans++
        try {
            Portions(sql, args.asList(), ::cursor).forEach { row(CursorRow(it)) }
        } finally {
            scans--
        }
    }

    override fun execute(sql: String, vararg args: Any?): Int {
        check(!over) { ENDED }
        check(scans == 0) { "Nothing can be written while a scan is under way" }
        return db.compileStatement(sql).use {
            it.bindAllArgs(*args)
            it.executeUpdateDelete()
        }
    }

    private fun cursor(sql: String, args: List<Any?>): Cursor {
        check(!over) { ENDED }
        return db.rawQuery(sql, *args.toTypedArray())
    }

    private companion object {
        const val ENDED = "This transaction has ended"
    }
}

private class CursorRow(private val cursor: Cursor) : Row {
    override fun isNull(column: Int): Boolean = cursor.isNull(column)

    override fun long(column: Int): Long = cursor.getLong(column)

    override fun double(column: Int): Double = cursor.getDouble(column)

    override fun text(column: Int): String = cursor.getString(column)

    override fun blob(column: Int): ByteArray = cursor.getBlob(column)
}
