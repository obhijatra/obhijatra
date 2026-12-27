// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.hex
import io.github.obhijatra.app.core.crypto.hmacSha256
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.each
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.sync.EntityChange
import io.github.obhijatra.app.sync.device.sync.ListItem
import io.github.obhijatra.app.sync.device.unlessDamaged
import java.io.InputStream
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable

// Shared lists can have 100,000 rows. Encrypting each row by itself would make reading a list take many
// seconds on a weak phone, and one box per list would have to be written again for every change. So rows are
// kept in blocks, in the order in which they arrived:
//
// - every page of changes adds one new block per list and never touches the old ones;
// - each block has a small index (IDs and labels) and a larger body (the values), encrypted apart;
// - of several copies of a row, the one in the newest block counts;
// - removed rows are listed in blocks of the unnamed list "", because the server does not say which list a
//   removed row was in.
//
// Opening a list reads only the indexes, one after the other. Blocks that are small or mostly out of date are
// merged by tidy() once in a while.
//
// What this phone's own records change is kept apart (Changes.kt) and shown in place of the server's row when
// a list is opened.

/** A row as the server sent it. */
internal data class PulledRow(
    /** Names the row between server and phone only. */
    val id: String,
    /** The row's ID in forms and records. */
    val uuid: String,
    val label: String,
    val version: Long,
    val data: Map<String, String>
)

/** A row as forms and screens see it, with this phone's own changes. */
data class ListRow(
    val uuid: String,
    val label: String,
    val version: Long,
    /** The server's version that this is made from; 0 for a row that was made here. */
    val trunk: Long,
    val data: Map<String, String>
)

/** Encrypted blocks that are ready to be stored in the same transaction as the page they came from. */
internal class PreparedBlocks(val first: Long, val next: Long, val blocks: List<PreparedBlock>)

internal class PreparedBlock(val row: BlockRow, val index: ByteArray, val body: ByteArray?)

@Serializable
internal class BlockIndex(
    val id: List<String>,
    /** Empty if all are the same as the IDs, or where one is. */
    val uuid: List<String> = emptyList(),
    val label: List<String> = emptyList()
) {
    fun uuidAt(at: Int): String = uuid.getOrNull(at)?.ifEmpty { null } ?: id[at]
}

@Serializable
internal class BlockBody(val version: List<Long>, val data: List<Map<String, String>>)

internal class OpenList(val list: String, val view: ListView)

private const val REMOVED = ""
internal const val BLOCK_SIZE = 1000

/** A list is tidied when it has this many blocks that are worth merging, and never more than twice as many at once. */
private const val ENOUGH_TO_MERGE = 12

class Rows internal constructor(
    private val c: VaultContext,
    private val changes: Changes,
    private val item: suspend (list: String) -> ListItem?
) {
    /** Number of the next block when [tidy] ran last: nothing new since then, nothing to tidy. */
    @Volatile
    private var tidied = -1L

    /** Opens one list for looking things up. */
    suspend fun list(list: String): ListView = fresh(list) { it }

    /** One row by its ID in forms, or null if the list does not have it. */
    suspend fun row(list: String, uuid: String): ListRow? = fresh(list) { it.get(uuid) }

    /** The whole list as the CSV file that forms expect. */
    suspend fun csv(list: String, properties: List<String>): InputStream =
        fresh(list) { it.csv(properties, branches()) }

    /** Works on a list and starts again once if it was tidied meanwhile. */
    private suspend fun <T> fresh(list: String, work: suspend (ListView) -> T): T = c.off {
        try {
            work(open(list))
        } catch (e: DeviceError) {
            if (!e.isCode(NOT_FOUND)) throw e
            c.opened().list = null
            work(open(list))
        }
    }

    private suspend fun open(list: String): ListView {
        val opened = c.opened()
        val blocks = c.db.read { Tables.blocks.all(it, list) + Tables.blocks.all(it, REMOVED) }.sortedBy { it.n }
        val item = item(list)
        val own = changes.runs(item?.project.orEmpty(), item?.name.orEmpty())
        val last = opened.list?.takeIf { it.list == list && it.view.pulled.blocks == blocks }?.view
        if (last != null && last.runs.isSame(own)) return last
        // Two long lists at once would be too many for a small phone.
        if (last == null) opened.list = null
        // After a change of this phone's own the names of all other rows need not be read again.
        val pulled = last?.pulled ?: PulledRows(blocks, blocks.map { index(it) }) { body(list, it) }
        return ListView(pulled, own).also { opened.list = OpenList(list, it) }
    }

    /**
     * How this phone will show the changes that a finished record makes to one list, without those that it must not
     * show. The next form continues from what is shown, and the server follows that back version by version. So a
     * change is shown only on exactly the row that its form had: on the run that is there, or as the first of a new
     * one. Otherwise the server's row is shown until it has dealt with the record. A record can have thousands, so
     * the list is opened once.
     */
    internal suspend fun overlay(list: ListItem, changes: List<EntityChange>): List<Change> = fresh(list.id) { view ->
        val branches = branches()
        // Rows of the same block one after the other, because only the values of one block are in memory.
        changes.sortedBy { view.pulled.placeOrEnd(it.row) }
            .mapNotNull { unlessDamaged { overlayOn(view, list, it, branches) } }
    }

    private suspend fun overlayOn(view: ListView, list: ListItem, from: EntityChange, branches: Branches): Change? {
        val made = Change(
            list.project,
            list.name,
            from.row,
            values = emptyMap(),
            base = from.base,
            trunk = from.trunk ?: from.base,
            branch = from.branch
        )
        // The version that the first change of a run is made on. A row that was made here has 1.
        val first = if (from.trunk == null) from.base else from.trunk.takeIf { it > 0 } ?: 1
        val run = view.runs[from.row]
        if (run != null) {
            val same = from.trunk == null || from.trunk == run.trunk
            if (!from.update || !same || (from.base != first && from.branch != run.branch)) return null
            return made.copy(trunk = run.trunk, branch = run.branch).differing(from, run.at(from.base))
        }
        val fresh = made.copy(branch = from.branch.ifEmpty { branches.of(made.trunk) })
        if (!view.has(from.row)) {
            // A change of a row that is not there would bring back what the server took away, and the server does
            // not make rows without a label either.
            if (!from.create || from.label.isEmpty()) return null
            return fresh.copy(base = 0, trunk = 0).differing(from, nothing)
        }
        val on = (if (from.update && from.base == first) view.pulled.at(from.row, first) else null) ?: return null
        return fresh.copy(on = on).differing(from, on.look)
    }

    private suspend fun branches(): Branches {
        val runs = c.db.read { Meta.runs.get(it) } ?: 0
        return Branches(c.with(c.opened().index) { hex(hmacSha256(it, "branch|$runs".utf8())) })
    }

    // ---- Blocks ----

    /** Encrypts the changes of one page: rows by list, and the IDs of removed rows. */
    internal suspend fun prepare(
        first: Long,
        generation: Long,
        put: Map<String, List<PulledRow>>,
        gone: List<String>
    ): PreparedBlocks = c.off {
        var next = first
        val blocks = put.flatMap { (list, rows) ->
            rows.chunked(BLOCK_SIZE).map { block(list, next++, generation, it) }
        }.toMutableList()
        if (gone.isNotEmpty()) {
            val index = lock(INDEXES, REMOVED, next, BlockIndex.serializer(), BlockIndex(gone))
            blocks += PreparedBlock(BlockRow(REMOVED, next++, generation, gone.size), index, null)
        }
        PreparedBlocks(first, next, blocks)
    }

    private fun block(list: String, n: Long, generation: Long, rows: List<PulledRow>): PreparedBlock {
        val same = rows.all { it.uuid == it.id }
        val index = BlockIndex(
            id = rows.map { it.id },
            uuid = if (same) emptyList() else rows.map { if (it.uuid == it.id) "" else it.uuid },
            label = rows.map { it.label }
        )
        val body = BlockBody(rows.map { it.version }, rows.map { it.data })
        return PreparedBlock(
            BlockRow(list, n, generation, rows.size),
            lock(INDEXES, list, n, BlockIndex.serializer(), index),
            lock(BODIES, list, n, BlockBody.serializer(), body)
        )
    }

    internal fun put(tx: Writer, prepared: PreparedBlocks) = prepared.blocks.forEach {
        Tables.blocks.put(tx, it.row)
        Tables.blockIndexes.put(tx, it.row.list, it.row.n, box = it.index)
        if (it.body != null) Tables.blockBodies.put(tx, it.row.list, it.row.n, box = it.body)
    }

    /** Removes a whole list. */
    internal fun drop(tx: Writer, list: String) = Tables.blocks.all(tx, list).forEach { drop(tx, it) }

    /** Removes what a complete state did not mention again. */
    internal fun dropOlder(tx: Writer, generation: Long) =
        Tables.blocks.all(tx).filter { it.generation < generation }.forEach { drop(tx, it) }

    private fun drop(tx: Writer, block: BlockRow) {
        Tables.blocks.delete(tx, block.list, block.n)
        Tables.blockIndexes.delete(tx, block.list, block.n)
        Tables.blockBodies.delete(tx, block.list, block.n)
    }

    private suspend fun index(b: BlockRow): BlockIndex =
        open(INDEXES, b.list, b.n, BlockIndex.serializer(), c.db.read { Tables.blockIndexes.get(it, b.list, b.n) })

    private suspend fun body(list: String, n: Long): BlockBody =
        open(BODIES, list, n, BlockBody.serializer(), c.db.read { Tables.blockBodies.get(it, list, n) })

    private fun <T> lock(table: String, list: String, n: Long, serializer: KSerializer<T>, value: T) =
        c.lockJson(table, "$list|$n", serializer, value)

    /**
     * A block that is not there was merged since the list was opened; see [fresh]. Nobody may work with a list that
     * lacks rows, so with a damaged block it stays closed until the server has sent it again.
     */
    private suspend fun <T> open(table: String, list: String, n: Long, serializer: KSerializer<T>, box: ByteArray?): T =
        c.pulled { c.openJson(table, "$list|$n", serializer, box ?: throw DeviceError(NOT_FOUND)) }

    // ---- Tidying ----

    /** Merges blocks that are small or mostly out of date. Never while a page of the pull is being stored. */
    internal suspend fun tidy() = c.off {
        if (nextBlock() != tidied) {
            val lists = c.db.read { Tables.blocks.all(it) }.groupBy { it.list }
            // One that is damaged comes again, and is tidied then.
            each(lists.keys - REMOVED) { while (tidyList(it)) c.opened() }?.let { return@off }
            val removed = lists[REMOVED].orEmpty()
            if (removed.size >= ENOUGH_TO_MERGE) tidyRemoved(removed)
            tidied = nextBlock()
        }
    }

    private suspend fun nextBlock(): Long = c.db.read { Meta.pull.get(it) }?.nextBlock ?: 0

    /** True if there may be more to merge. */
    private suspend fun tidyList(list: String): Boolean {
        val pulled = open(list).pulled
        val worth = pulled.usage().filter { (block, live) -> live < block.count / 2 || block.count < BLOCK_SIZE / 2 }
        if (worth.size < ENOUGH_TO_MERGE) return false
        val some = worth.take(2 * ENOUGH_TO_MERGE).map { it.block }
        return replace(some, mapOf(list to some.flatMap { pulled.liveRowsOf(it.n) }), emptyList())
    }

    /** Forgets removals that hide nothing any more. */
    private suspend fun tidyRemoved(blocks: List<BlockRow>) {
        val removedIn = HashMap<String, Long>()
        for (block in blocks) index(block).id.forEach { removedIn.merge(it, block.n, ::maxOf) }
        val newest = HashMap<String, Long>()
        for (block in c.db.read { Tables.blocks.all(it) }.filter { it.list != REMOVED }) {
            index(block).id.forEach { if (it in removedIn) newest.merge(it, block.n, ::maxOf) }
        }
        // A row that came back later is not hidden, so its removal must not move past it.
        val needed = newest.filter { (id, n) -> n < removedIn.getValue(id) }.keys
        replace(blocks, emptyMap(), needed.toList())
    }

    private suspend fun replace(old: List<BlockRow>, put: Map<String, List<PulledRow>>, gone: List<String>): Boolean {
        val pull = c.db.read { Meta.pull.get(it) } ?: return false
        val blocks = prepare(pull.nextBlock, old.maxOf { it.generation }, put, gone)
        return c.db.write { tx ->
            val now = Meta.pull.get(tx)
            if (now?.nextBlock != blocks.first) return@write false
            put(tx, blocks)
            old.forEach { drop(tx, it) }
            Meta.pull.put(tx, now.copy(nextBlock = blocks.next))
            true
        }
    }

    private companion object {
        const val INDEXES = "block_indexes"
        const val BODIES = "block_bodies"
        val nothing = Look("", emptyMap())
    }
}

/**
 * Names this phone's own run of changes to a row since a version from the server: a UUID made from a number of
 * this phone and that version, so that a new version begins a new run. So does the end of another run: this one
 * may have been on the same version and refused by the server. The name is given for rows without changes too,
 * because the first change must carry it already.
 */
internal class Branches(mac: String) {
    private val first = with(mac) {
        "${substring(0, 8)}-${substring(8, 12)}-4${substring(13, 16)}-a${substring(17, 20)}"
    }
    private val last = mac.substring(20, 32).toLong(16)

    fun of(trunk: Long): String = "$first-${((last + trunk) and MASK).toString(16).padStart(12, '0')}"

    private companion object {
        const val MASK = (1L shl 48) - 1
    }
}
