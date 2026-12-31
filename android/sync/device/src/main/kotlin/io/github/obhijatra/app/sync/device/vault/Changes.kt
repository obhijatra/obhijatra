// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.sync.EntityChange
import io.github.obhijatra.app.sync.device.unlessDamaged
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

/** Names the row that a change is made to, over all lists. */
private fun placeOf(project: String, list: String, row: String) = "$project\n$list\n$row"

/** The runs in one list, by row. */
internal class OwnRuns(private val changes: Shelf<OwnChange>, project: String, list: String) {
    private val first = placeOf(project, list, "")

    operator fun get(row: String): Run? = changes.of(first + row).takeIf(::isWhole)?.let(::runOf)

    operator fun contains(row: String): Boolean = isWhole(changes.of(first + row))

    /** Every run, by row. */
    val all: Map<String, Run> by lazy {
        changes.groups.filter { (place, steps) -> place.startsWith(first) && isWhole(steps) }
            .entries.associate { (place, steps) -> place.removePrefix(first) to runOf(steps) }
    }

    fun isSame(other: OwnRuns): Boolean = first == other.first && changes === other.changes

    private fun runOf(steps: List<OwnChange>) = Run(steps.map { it.change })

    /** Of a run that has lost its beginning nobody knows what it lay on. */
    private fun isWhole(steps: List<OwnChange>): Boolean =
        steps.firstOrNull()?.change?.let { it.on != null || (it.trunk == 0L && it.base == 0L) } == true
}

/**
 * All changes of this phone, by record and number, and together those of one row in the order in which they count. One
 * that is damaged is left out: the server makes it when it has the record.
 */
internal fun ownChangesOf(c: VaultContext): LiveCopy<*, Shelf<OwnChange>> = LiveCopy(
    c.db,
    setOf(Tables.changes),
    read = { tx -> Tables.changes.all(tx) },
    make = { rows ->
        none.with(rows.associate { Tables.changes.keyOf(it.record, it.n) to unlessDamaged { c.openChange(it) } })
    },
    change = { old, edits ->
        old.with(
            edits.of(Tables.changes).mapValues { (key, row) ->
                // Mostly only what is noted beside the encrypted part has changed.
                val same = old[key]?.takeIf { row != null && it.row.box.contentEquals(row.box) }
                row?.let { same?.copy(row = it) ?: unlessDamaged { c.openChange(it) } }
            }
        )
    }
)

private val none = Shelf<OwnChange>(
    { (_, change) -> placeOf(change.project, change.list, change.row) },
    compareBy({ it.row.seq }, { it.row.n }, { it.row.record })
)

private fun VaultContext.openChange(row: ChangeRow) =
    OwnChange(row, openJson("changes", Tables.changes.keyOf(row.record, row.n), Change.serializer(), row.box))

internal class Changes(private val c: VaultContext) {
    /** Every change that is still shown, in the order in which the records were finished. */
    suspend fun all(): List<OwnChange> =
        c.off { c.changes().values.sortedWith(compareBy({ it.row.seq }, { it.row.n }, { it.row.record })) }

    /** The changes to one list that are still shown. */
    suspend fun runs(project: String, list: String) = OwnRuns(c.changes(), project, list)

    /** What the revisions of one record have changed that were finished here. */
    suspend fun ofGroup(group: String): List<ChangeRow> =
        c.off { c.changes().values.map { it.row }.filter { it.group == group } }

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
     * The changes for which [itemOf] knows another item of the server than is noted. That is needed once their
     * records are deleted here.
     */
    suspend fun withOtherItem(itemOf: (ChangeRow) -> String?): List<ChangeRow> =
        c.changes().values.map { it.row }.filter { row -> (itemOf(row) ?: row.item) != row.item }

    /**
     * Drops the runs that the server has dealt with. Asked for at the end of a pull, when Records.noteReviews()
     * has written down which items tell about which changes. [isSettled]
     * says of an item whether everything in its record has been dealt with, and null if there is no such item.
     */
    suspend fun drop(isSettled: (item: String) -> Boolean?) {
        val own = c.changes()
        val pull = c.db.read { Meta.pull.get(it) }
        if (own.size == 0 || pull == null || pull.open) return
        val done = own.groups.values
            .filter { run -> run.all { (row) -> row.refused || isDealtWith(row, pull, isSettled) } }
            .flatten()
        if (done.isEmpty()) return
        c.db.write { tx ->
            for ((row) in done) Tables.changes.delete(tx, row.record, row.n)
            // The next change of these rows must not look like one more of the same run.
            Meta.runs.put(tx, (Meta.runs.get(tx) ?: 0) + 1)
        }
        c.changed(Topic.ROWS)
    }

    private fun isDealtWith(row: ChangeRow, pull: PullState, isSettled: (item: String) -> Boolean?) =
        isHeardOf(row.receivedIn, pull) && (isSettled(row.item) ?: isGone(row.item, row.receivedIn, pull))

    private fun lock(row: ChangeRow, change: Change) =
        row.copy(box = c.lockJson("changes", Tables.changes.keyOf(row.record, row.n), Change.serializer(), change))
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
