// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.DamagedException
import io.github.obhijatra.app.core.crypto.MemoryKey
import io.github.obhijatra.app.core.crypto.lockBytes
import io.github.obhijatra.app.core.crypto.openBytes
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.isOwnFault
import io.github.obhijatra.app.sync.device.phone.Phone
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer

/**
 * What is in memory only while the store is open. Locking drops all of it at once, so that what somebody was
 * still working on at that moment does not get into the caches of the next time.
 */
internal class Opened(
    /** Encrypts everything. */
    val data: MemoryKey,
    /** Makes names for files that say nothing about their content. */
    val index: MemoryKey
) {
    /** The names of files that forms need, by their hash. */
    val fileIds = ConcurrentHashMap<String, String>()

    /** The list that was opened last. Forms ask for the same one again and again. */
    @Volatile
    var list: OpenList? = null

    /** Forgets what can be decrypted again. */
    fun trim() {
        fileIds.clear()
        list = null
    }
}

/** What is kept of all records and of all own changes of lists while the store is open. */
private class OpenCopies(c: VaultContext) {
    val records = OpenRecords.of(c)
    val changes = ownChangesOf(c)
    val all = listOf(records, changes)
}

/** What the parts of a vault share. */
internal class VaultContext(
    val person: String,
    /** The version of the app. */
    val app: String,
    val phone: Phone,
    private val work: CoroutineDispatcher
) {
    val db = openVaultStore(phone.databases, person)
    val news = News()
    val writing = WriteLock()

    private val ledger = Ledger.of(db).also(db::follow)

    @Volatile
    private var opened: Opened? = null

    @Volatile
    private var copies: OpenCopies? = null
    val unlocked = MutableStateFlow(false)
    private val alone = ConcurrentHashMap<String, Mutex>()

    fun changed(vararg topics: Topic) = news.tell(*topics)

    /** Runs what takes a while, encryption above all, away from the main thread. */
    suspend fun <T> off(task: suspend () -> T): T = withContext(work) { task() }

    /** Runs one [task] of this name at a time. */
    suspend fun <T> alone(name: String, task: suspend () -> T): T =
        alone.computeIfAbsent(name) { Mutex() }.withLock { task() }

    // ---- Open and locked ----

    /** Throws LOCKED while the store is locked. */
    fun opened(): Opened = opened ?: throw DeviceError(LOCKED)

    /** With null everything is forgotten. Returns whether the store was open. */
    @Synchronized
    fun open(fresh: Opened?): Boolean {
        val old = opened
        copies?.all?.forEach(db::forget)
        copies = fresh?.let { OpenCopies(this) }?.also { it.all.forEach(db::follow) }
        opened = fresh
        unlocked.value = fresh != null
        old?.trim()
        old?.data?.destroy()
        old?.index?.destroy()
        return old != null
    }

    /** Lets go of what can be read again. */
    fun trim() {
        opened?.trim()
        copies?.all?.forEach { it.forget() }
        ledger.forget()
    }

    // ---- What is kept in memory ----

    /** How sending stands, also while the store is locked. */
    suspend fun ledger(): Ledger = ledger.now()

    /** What lists need of every record. Throws LOCKED, also if the store is locked meanwhile. */
    suspend fun records(): OpenRecords = copy { it.records.now() }

    /** This phone's own changes of lists. Throws LOCKED, also if the store is locked meanwhile. */
    suspend fun changes(): Shelf<OwnChange> = copy { it.changes.now() }

    private suspend fun <T> copy(ask: suspend (OpenCopies) -> T): T {
        val mine = copies ?: throw DeviceError(LOCKED)
        return ask(mine).also { if (copies !== mine) throw DeviceError(LOCKED) }
    }

    // ---- Encryption ----

    fun lock(table: String, row: String, plain: ByteArray, column: String = BOX): ByteArray =
        with(opened().data) { lockBytes(it, place(table, row, column), plain) }

    fun open(table: String, row: String, box: ByteArray, column: String = BOX): ByteArray =
        with(opened().data) { openBytes(it, place(table, row, column), box) }

    fun <T> lockJson(table: String, row: String, serializer: KSerializer<T>, value: T): ByteArray =
        lock(table, row, rowJson.encodeToString(serializer, value).utf8())

    fun <T> openJson(table: String, row: String, serializer: KSerializer<T>, box: ByteArray): T =
        rowJson.decodeFromString(serializer, text(open(table, row, box)))

    /** The store can be locked at any moment, also while something is being encrypted. */
    inline fun <T> with(key: MemoryKey, work: (MemoryKey) -> T): T = try {
        work(key)
    } catch (e: DamagedException) {
        throw DeviceError(DAMAGED, cause = e)
    } catch (e: Exception) {
        throw if (key.isDestroyed) DeviceError(LOCKED, cause = e) else e
    }

    /** Names the place of one encrypted value: format version, person, table, row and column. */
    fun place(table: String, row: String, column: String = BOX) = "obhijatra-vault/1|$person|$table|$row|$column"

    // ---- What cannot be read any more ----

    /**
     * Lets the next pull bring everything once more, because something from the server cannot be read here any more.
     * Until that has ended, nobody concludes anything from what is missing.
     */
    suspend fun fetchAllAgain() {
        try {
            db.write { tx ->
                // Asked for already. What is damaged stays until everything is here.
                val now = Meta.pull.get(tx)?.takeIf { !it.again } ?: return@write
                Meta.pull.put(tx, now.copy(cursor = "", open = true, resetting = false, again = true))
            }
        } catch (e: DeviceError) {
            // Whoever comes across it next asks again.
            if (!e.isOwnFault) throw e
        }
    }

    /** What came from the server, once it has been read. When it is damaged, the server is asked for it again. */
    suspend fun <T> pulled(read: suspend () -> T): T = try {
        read()
    } catch (e: DeviceError) {
        if (e.isCode(DAMAGED)) fetchAllAgain()
        throw e
    }

    // ---- Space ----

    /** Fails early when something will not fit, instead of filling the disk first. Answers are always tried. */
    fun ensureRoom(bytes: Long, leave: Long = FOR_ANSWERS) {
        if (bytes > 0 && bytes + leave > phone.freeSpace()) throw DeviceError(STORAGE_FULL)
    }

    companion object {
        private const val BOX = "box"

        /** Files leave this much, so that answers can still be saved, and records be sent, which makes room. */
        private const val FOR_ANSWERS = 20L shl 20

        /** What is sealed to be sent, and news from the server, leave this much for what the app has to note. */
        const val FOR_NOTES = FOR_ANSWERS / 2
    }
}

/**
 * Held by everyone who is writing files, so that a half-written file is not taken for litter: [sweep] does
 * nothing while anybody writes, and whoever wants to write waits until it has ended.
 */
internal class WriteLock {
    private val sweeping = Mutex()
    private val writers = AtomicInteger()

    suspend fun <T> write(task: suspend () -> T): T {
        sweeping.withLock { writers.incrementAndGet() }
        try {
            return task()
        } finally {
            writers.decrementAndGet()
        }
    }

    suspend fun sweep(task: suspend () -> Unit) = sweeping.withLock { if (writers.get() == 0) task() }
}
