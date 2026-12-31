// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.Writer
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

// A phone in the field can hold thousands of records, and every list, every count of what is unsent and every turn of
// the sync needs something of all of them. So that is kept in memory. The database stays the truth: a copy is made
// from it, and from then on hears of every row that a transaction has put or deleted, once that is stored. After
// anything that leaves a doubt about what is stored, the copy is thrown away and made again by whoever asks next.

/** After so many changes that nobody asked for, it is as quick to read everything again. */
private const val MOST_WAITING = 2000

/** The rows that were put and deleted in the tables of which there are copies, in one transaction or in several. */
internal class Edits {
    private val byTable = HashMap<Table<*>, HashMap<String, Any?>>()

    /** Tables of which many rows were deleted at once, so that nobody has noted which. */
    private val unknown = HashSet<Table<*>>()
    val isEmpty: Boolean get() = byTable.isEmpty() && unknown.isEmpty()
    val isUnknown: Boolean get() = unknown.isNotEmpty()
    val size: Int get() = byTable.values.sumOf { it.size }

    /** The row under this key is now [row], or gone. What was noted of it before does not count any more. */
    fun <T : Any> note(table: Table<T>, key: String, row: T?) {
        byTable.getOrPut(table) { HashMap() }[key] = row
    }

    fun noteUnknown(table: Table<*>) {
        unknown += table
    }

    /** Adds what happened later in these tables. */
    fun add(later: Edits, tables: Set<Table<*>>) {
        for (table in tables) later.byTable[table]?.let { byTable.getOrPut(table) { HashMap() } += it }
        unknown += later.unknown.intersect(tables)
    }

    /** By key: the rows that were put, and null for those that were deleted. */
    @Suppress("UNCHECKED_CAST") // note() takes only rows of the same table.
    fun <T : Any> of(table: Table<T>): Map<String, T?> = byTable[table].orEmpty() as Map<String, T?>
}

/** A transaction whose changes are heard of by the copies in memory. */
internal class NotedWriter(private val tx: Writer, val edits: Edits) : Writer by tx

/**
 * Something that is made from the whole store once, and then changed with it: [read] takes the rows out of the
 * database, [make] and [change] work them in, which may take a while and is never done inside a transaction. [S]
 * itself never changes, so whoever has got one can go on with it.
 */
internal class LiveCopy<R, S : Any>(
    private val store: Store,
    /** The tables that it is made from. */
    private val tables: Set<Table<*>>,
    private val read: (Reader) -> R,
    private val make: (R) -> S,
    private val change: (S, Edits) -> S
) {
    private val alone = Mutex()

    /** Null while nothing is known; then nobody listens to the store either. */
    private var state: S? = null

    /** What has been stored since [state] was made, or since the rows for it were read. */
    private var news: Edits? = null

    /** How things stand after everything that was stored before this was called. */
    suspend fun now(): S = alone.withLock {
        try {
            var now = step()
            while (now == null) now = step()
            now
        } catch (e: Throwable) {
            forget()
            throw e
        }
    }

    /** Null if everything was forgotten meanwhile. */
    private suspend fun step(): S? {
        val mine = Edits()
        val (old, edits) = take(mine)
        if (old == null || edits == null) return put(mine, make(store.still(read) { listen(mine) }))
        return if (edits.isEmpty) old else put(mine, change(old, edits))
    }

    @Synchronized
    private fun take(next: Edits): Pair<S?, Edits?> = (state to news).also { if (state != null) news = next }

    @Synchronized
    private fun listen(from: Edits) {
        news = from
    }

    @Synchronized
    private fun put(since: Edits, fresh: S): S? {
        if (news !== since) return null
        state = fresh
        return fresh
    }

    /** Hears what a transaction has stored, in the order of the transactions. */
    @Synchronized
    fun hear(edits: Edits) {
        val waiting = news ?: return
        waiting.add(edits, tables)
        if (waiting.isUnknown || waiting.size > MOST_WAITING) forget()
    }

    /** Lets go of everything. Whoever asks next reads it again. */
    @Synchronized
    fun forget() {
        state = null
        news = null
    }
}
