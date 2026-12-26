// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.sync.EntityChange
import kotlinx.serialization.Serializable

// Lists change by the records people make: one form registers a household, and the next one chooses it. The
// server does this when a record arrives, and until then this phone does it for itself (contracts/osp-v1.md,
// "Shared lists"). Its own changes of one row are a run: they lie on the version of the row that they were made
// on, even when the server has a newer one by now, because the next form continues what the last one showed.
// When the server has dealt with all of them, the run is dropped as a whole, and the server's version is shown.

/** What a row says: its label and its values. */
internal class Look(val label: String, val data: Map<String, String>)

/** A row as the server had it when a run began. */
@Serializable
internal data class Shown(val label: String, val version: Long, val data: Map<String, String>) {
    val look: Look get() = Look(label, data)
}

/** One change of a row, as this phone shows it. */
@Serializable
internal data class Change(
    val project: String,
    /** The name of the list in the project. */
    val list: String,
    val row: String,
    /** Only what differs from what the form showed: two records may change one row side by side. */
    val label: String? = null,
    val values: Map<String, String>,
    /** What the form showed: the row's __version, 0 for a row that did not exist. */
    val base: Long,
    /** The server's version under the run; 0 for a row that was made here. */
    val trunk: Long,
    val branch: String,
    /** What the run lies on; null for a row that was made here. Only its first change says so. */
    val on: Shown? = null
)

/** A change with what the store notes about it. */
internal data class OwnChange(val row: ChangeRow, val change: Change)

/** All changes of this phone to one row, oldest first. */
internal class Run(private val steps: List<Change>) {
    val trunk: Long get() = steps.first().trunk
    val branch: String get() = steps.first().branch

    /** Two records that were begun side by side count as one step, as the next one cannot tell them apart. */
    val version: Long get() = steps.maxOf { it.base } + 1

    /** The row as a form showed it at this version, or as it is now. */
    fun at(version: Long = Long.MAX_VALUE): Look {
        val on = steps.first().on
        val done = steps.filter { it.base < version }
        val data = on?.data.orEmpty().toMutableMap()
        done.forEach { data += it.values }
        return Look(done.lastOrNull { it.label != null }?.label ?: on?.label.orEmpty(), data)
    }
}

/** The runs in a list, by row. */
internal fun runsOf(own: List<OwnChange>): Map<String, Run> =
    own.map { it.change }.groupBy { it.row }.mapValues { (_, steps) -> Run(steps) }

internal class Changes(private val c: VaultContext) {
    /** Every change that is still shown, in the order in which the records were finished. */
    suspend fun all(): List<OwnChange> = c.off {
        c.db.read { Tables.changes.all(it) }
            .map { OwnChange(it, open(it)) }
            .sortedWith(compareBy({ it.row.seq }, { it.row.n }))
    }

    /** [about] says which record they belong to; its number and box are filled in here. */
    suspend fun prepare(about: ChangeRow, changes: List<Change>): List<ChangeRow> =
        c.off { changes.mapIndexed { n, change -> lock(about.copy(n = n), change) } }

    /** Takes over changes from another store of the same person, unless they are here. */
    suspend fun take(changes: List<OwnChange>) {
        val rows = c.off { changes.map { lock(it.row, it.change) } }
        c.db.write { tx ->
            for (row in rows) if (!Tables.changes.has(tx, row.record, row.n)) Tables.changes.put(tx, row)
        }
    }

    /**
     * Drops the runs that the server has dealt with. Asked for at the end of a pull, when Records.noteReviews()
     * has written down which items tell about which changes. [settled] says of an item whether everything in its
     * record has been dealt with, and does not have a missing item.
     */
    suspend fun drop(settled: Map<String, Boolean>) {
        val own = all()
        val pull = c.db.read { Meta.pull.get(it) }
        if (own.isEmpty() || pull == null || pull.open) return
        val done = own.groupBy { (_, change) -> Triple(change.project, change.list, change.row) }.values
            .filter { run -> run.all { (row) -> row.refused || isDealtWith(row, pull, settled) } }
            .flatten()
        if (done.isEmpty()) return
        c.db.write { tx ->
            for ((row) in done) Tables.changes.delete(tx, row.record, row.n)
            // The next change of these rows must not look like one more of the same run.
            Meta.runs.put(tx, (Meta.runs.get(tx) ?: 0) + 1)
        }
        c.changed(Topic.ROWS)
    }

    private fun isDealtWith(row: ChangeRow, pull: PullState, settled: Map<String, Boolean>) =
        isHeardOf(row.receivedIn, pull) && (settled[row.item] ?: isGone(row.item, row.receivedIn, pull))

    private fun lock(row: ChangeRow, change: Change) =
        row.copy(box = c.lockJson(TABLE, keyOf(row), Change.serializer(), change))

    private fun open(row: ChangeRow): Change {
        val key = keyOf(row)
        val read = c.opened().changes
        return read[key] ?: c.openJson(TABLE, key, Change.serializer(), row.box).also { read[key] = it }
    }

    private fun keyOf(row: ChangeRow) = "${row.record}|${row.n}"

    private companion object {
        const val TABLE = "changes"
    }
}

/** The parts of a record's change that differ from what its form showed. */
internal fun Change.differing(from: EntityChange, shown: Look): Change = copy(
    label = from.label.takeIf { it.isNotEmpty() && it != shown.label },
    values = from.values.filter { (property, value) -> value != shown.data[property].orEmpty() }
)

/** True if the newest pull began after the receipt came, so that it could tell about the record. */
internal fun isHeardOf(receivedIn: Long, pull: PullState): Boolean = !pull.open && receivedIn in 1..pull.number

/**
 * True for something whose item is not there although the server would have sent it: the item was deleted, or a
 * complete state has ended without it.
 */
internal fun isGone(item: String, receivedIn: Long, pull: PullState): Boolean =
    isHeardOf(receivedIn, pull) && (item.isNotEmpty() || pull.wholeIn >= receivedIn)

/** Changes the notes on every change of one record. Needs no key, because receipts come at any time. */
internal fun noteChanges(tx: Writer, record: String, news: (ChangeRow) -> ChangeRow) =
    Tables.changes.all(tx, record).forEach { Tables.changes.put(tx, news(it)) }
