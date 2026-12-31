// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.database.sqlite.SQLiteException
import io.github.obhijatra.app.sync.device.phone.Database
import io.github.obhijatra.app.sync.device.phone.Databases
import java.io.File
import java.io.IOException
import net.zetetic.database.DatabaseErrorHandler
import net.zetetic.database.Logger
import net.zetetic.database.NoopTarget
import net.zetetic.database.sqlcipher.SQLiteDatabase
import net.zetetic.database.sqlcipher.SQLiteGlobal

/**
 * SQLCipher databases in [folder]. Each file has a random key of its own, encrypted by [wrap]; without that
 * key the file says nothing, not even which tables it has.
 */
internal class SqlCipherDatabases(folder: File, wrap: KeyWrap, freeSpace: () -> Long) : Databases {
    private val files = DatabaseFiles(folder, wrap)
    private val faults = Faults(freeSpace)
    private val open = mutableMapOf<String, SqlCipherDatabase>()

    /** Returns at once. The file is opened by the first transaction, on the database's own thread. */
    @Synchronized
    override fun open(name: String): Database = open[name]?.takeUnless { it.closed }
        ?: SqlCipherDatabase({ connect(name) }, faults).also { open[name] = it }

    /** Waits for a transaction that is under way. */
    @Synchronized
    override fun delete(name: String) {
        open.remove(name)?.shut()
        try {
            files.delete(name)
        } catch (e: IOException) {
            throw faults.of(e)
        }
    }

    @Synchronized
    override fun names(): Set<String> = files.names()

    private fun connect(name: String): SQLiteDatabase {
        library.value
        val key = try {
            files.key(name)
        } catch (e: IOException) {
            throw faults.of(e)
        }
        val literal = rawKey(key)
        try {
            val db = SQLiteDatabase.openDatabase(files.database(name).path, literal, null, FLAGS, keepDamaged, null)
            try {
                for (setting in settings) db.rawQuery("PRAGMA $setting").use { it.moveToFirst() }
                return db
            } catch (e: SQLiteException) {
                db.close()
                throw e
            }
        } finally {
            // SQLCipher has its own copy inside, and never opens the file a second time.
            key.fill(0)
            literal.fill(0)
        }
    }

    private companion object {
        const val FLAGS = SQLiteDatabase.CREATE_IF_NECESSARY or SQLiteDatabase.ENABLE_WRITE_AHEAD_LOGGING

        val settings = listOf(
            // A write has reached the disk when it returns. The library's own setting for the write-ahead log
            // (NORMAL) loses the last records when the battery comes loose.
            "synchronous = FULL",
            "foreign_keys = ON",
            // What is deleted is overwritten, so that a key found out later opens no old data.
            "secure_delete = ON",
            // 4 MiB for pages, which holds a portion of a scan twice over; and as much for the write-ahead log
            // once its content has moved to the database.
            "cache_size = -4096",
            "journal_size_limit = 4194304",
            // Off: SQLCipher would lock and wipe each piece of memory that it uses, which slows down every read
            // and write. All it would hide is encrypted once more with the person's own key.
            "cipher_memory_security = OFF"
        )

        /** The library's own handler deletes damaged files in some builds. Here nobody deletes but the person. */
        val keepDamaged = DatabaseErrorHandler { _, _ -> }

        val library = lazy {
            System.loadLibrary("sqlcipher")
            // Everything that goes wrong is thrown; nothing about a database belongs in the phone's log.
            Logger.setTarget(NoopTarget())
            // One connection for each file: the settings above hold for the connection they were made on.
            SQLiteGlobal.setWALConnectionPoolSize(1)
        }

        /** SQLCipher takes a key in this form as it is, without spending time on deriving one from it. */
        fun rawKey(key: ByteArray): ByteArray {
            val digits = "0123456789abcdef"
            val literal = ByteArray(2 * key.size + 3)
            literal[0] = 'x'.code.toByte()
            literal[1] = '\''.code.toByte()
            key.forEachIndexed { i, byte ->
                literal[2 * i + 2] = digits[byte.toInt() shr 4 and 15].code.toByte()
                literal[2 * i + 3] = digits[byte.toInt() and 15].code.toByte()
            }
            literal[literal.size - 1] = '\''.code.toByte()
            return literal
        }
    }
}
