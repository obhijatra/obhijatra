// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.APP_TOO_OLD
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.phone.Database
import io.github.obhijatra.app.sync.device.phone.Databases
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.Writer
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * One change of layout. Migrations are numbered by their place in the list and never edited once released; a
 * new layout is a new entry at the end.
 */
internal typealias Migration = (Writer) -> Unit

/**
 * One database of this app, brought up to date before its first use. What is passed to [read] and [write] runs
 * on the database's own thread, as one transaction: everything in it is stored, or nothing. So it does nothing
 * slow in there: no encryption, no hashing, no key store.
 */
internal class Store(private val databases: Databases, val name: String, private val migrations: List<Migration>) {
    private val opening = Mutex()

    @Volatile
    private var database: Database? = null

    @Volatile
    private var gone = false

    suspend fun <T> read(work: (Reader) -> T): T = ready().read(work)

    /** Returns when the data has reached the disk. */
    suspend fun <T> write(work: (Writer) -> T): T = ready().write(work)

    suspend fun close() = opening.withLock {
        database?.close()
        database = null
    }

    /** Deletes the database for good. Blocks for a moment, so never call it on the main thread. */
    suspend fun destroy() {
        gone = true
        close()
        databases.delete(name)
    }

    private suspend fun ready(): Database = database ?: opening.withLock {
        if (gone) throw DeviceError(NOT_FOUND)
        database ?: databases.open(name).also {
            it.write(::migrate)
            database = it
        }
    }

    private fun migrate(tx: Writer) {
        val version = tx.query("PRAGMA user_version") { it.long(0) }.single().toInt()
        // A newer app has been here: this one cannot know what it must keep.
        if (version > migrations.size) throw DeviceError(APP_TOO_OLD)
        if (version == migrations.size) return
        migrations.drop(version).forEach { it(tx) }
        tx.execute("PRAGMA user_version = ${migrations.size}")
    }
}
