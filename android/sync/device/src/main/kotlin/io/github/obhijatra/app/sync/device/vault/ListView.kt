// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import java.io.InputStream
import java.text.Normalizer

/** A row in a list to choose from. */
data class RowName(val uuid: String, val label: String)

/**
 * One list as it was when it was opened. It has the names of all rows in memory and the values of a thousand,
 * so nobody keeps it for longer than a screen is shown.
 *
 * A row from the server is known by its place: the number that it has when all blocks are laid end to end.
 */
class ListView internal constructor(
    private val blocks: List<BlockRow>,
    private val indexes: List<BlockIndex>,
    own: List<OwnChange>,
    private val read: suspend (n: Long) -> BlockBody
) {
    /** The place of the first row of each block. */
    private val starts = IntArray(blocks.size + 1)

    /** Where the newest copy of each row from the server is, by its ID in forms. */
    private val places = HashMap<String, Int>()

    /** Places in order: the newest copy by the server's ID. */
    private val live: IntArray

    /** This phone's own changes, which hide what the server has. */
    private val runs = runsOf(own)

    /** The body that was read last: rows near each other are often asked for together. */
    @Volatile
    private var recent: Pair<Long, BlockBody>? = null

    init {
        indexes.forEachIndexed { block, index -> starts[block + 1] = starts[block] + index.id.size }
        val seen = HashSet<String>()
        val found = IntArray(starts.last())
        var first = found.size
        // From the newest block back: the first copy of a row counts, unless it was removed after that.
        for (block in blocks.indices.reversed()) {
            val index = indexes[block]
            for (at in index.id.indices.reversed()) {
                if (!seen.add(index.id[at]) || blocks[block].list.isEmpty()) continue
                found[--first] = starts[block] + at
                places.putIfAbsent(index.uuidAt(at), starts[block] + at)
            }
        }
        live = found.copyOfRange(first, found.size)
    }

    val size: Int = places.size + runs.keys.count { it !in places }

    /** Ordered by label and then by ID, so that every phone has the same order. */
    private val names: List<RowName> by lazy {
        val all = ArrayList<RowName>(size)
        for ((uuid, place) in places) if (uuid !in runs) all += RowName(uuid, labelAt(place))
        for ((uuid, run) in runs) all += RowName(uuid, run.at().label)
        all.sortWith { a, b ->
            compareCodePoints(a.label, b.label).takeIf { it != 0 } ?: compareCodePoints(a.uuid, b.uuid)
        }
        all
    }

    fun has(uuid: String): Boolean = uuid in places || uuid in runs

    suspend fun get(uuid: String): ListRow? {
        runs[uuid]?.let { return ownRow(uuid, it) }
        return places[uuid]?.let { rowAt(it) }?.shown()
    }

    /**
     * Rows whose label contains the text, whatever its case, in the order of the list. Takes a while in a long
     * list, like [uuids], so neither is called on the main thread.
     */
    fun find(text: String, limit: Int = 50): List<RowName> {
        val wanted = fold(text)
        return names.asSequence().filter { wanted in fold(it.label) }.take(limit).toList()
    }

    /** The IDs of all rows, in the order of the list. */
    fun uuids(): List<String> = names.map { it.uuid }

    internal fun run(uuid: String): Run? = runs[uuid]

    /** The row as the server had it at this version, if a copy of that is still here. */
    internal suspend fun pulledAt(uuid: String, version: Long): Shown? {
        for (block in blocks.indices.reversed()) {
            val index = indexes[block]
            if (blocks[block].list.isEmpty()) continue
            val at = index.id.indices.firstOrNull { index.uuidAt(it) == uuid } ?: continue
            val row = rowAt(starts[block] + at)
            if (row.version == version) return Shown(row.label, version, row.data)
        }
        return null
    }

    /**
     * The list as the CSV file that forms expect (contracts/osp-v1.md, "Shared lists"). Values are decrypted
     * block by block, so only the text itself is in memory at the end.
     */
    internal suspend fun csv(properties: List<String>, branches: Branches): InputStream {
        val lines = SortedLines(starts.last() + runs.size)

        fun add(place: Int, r: ListRow, branch: String) {
            val trunk = if (r.trunk > 0) r.trunk.toString() else ""
            val first = listOf(r.uuid, r.label, r.version.toString(), trunk, branch.ifEmpty { branches.of(r.trunk) })
            lines.add(place, first + properties.map { r.data[it].orEmpty() })
        }
        for ((block) in usage()) {
            for (place in liveIn(block.n)) rowAt(place).let { if (it.uuid !in runs) add(place, it.shown(), "") }
        }
        // Rows of this phone's own get places after all others.
        val own = runs.entries.withIndex().associate { (i, entry) -> entry.key to starts.last() + i }
        for ((uuid, run) in runs) add(own.getValue(uuid), ownRow(uuid, run), run.branch)
        val head = listOf("name", "label", "__version", "__trunkVersion", "__branchId") + properties
        return lines.read(head, names.asSequence().map { own[it.uuid] ?: places.getValue(it.uuid) })
    }

    /** How many rows of each block still count. */
    internal fun usage(): List<Usage> = blocks.filter { it.list.isNotEmpty() }.map { Usage(it, liveIn(it.n).size) }

    internal data class Usage(val block: BlockRow, val live: Int)

    /** The rows of one block that still count, as the server sent them. */
    internal suspend fun liveRowsOf(n: Long): List<PulledRow> = liveIn(n).map { rowAt(it) }

    private fun liveIn(n: Long): List<Int> {
        val block = blocks.indexOfFirst { it.n == n }
        return live.asList().subList(firstFrom(starts[block]), firstFrom(starts[block + 1]))
    }

    private fun firstFrom(place: Int): Int = live.binarySearch(place).let { if (it < 0) -it - 1 else it }

    private fun blockOf(place: Int): Int {
        // Removed rows and empty blocks share the start of the next one, so this is not always the first match.
        var block = starts.binarySearch(place).let { if (it < 0) -it - 2 else it }
        while (starts[block + 1] <= place) block++
        return block
    }

    private fun labelAt(place: Int): String = blockOf(place).let { indexes[it].label[place - starts[it]] }

    private suspend fun rowAt(place: Int): PulledRow {
        val block = blockOf(place)
        val at = place - starts[block]
        val index = indexes[block]
        val body = body(blocks[block].n)
        return PulledRow(index.id[at], index.uuidAt(at), index.label[at], body.version[at], body.data[at])
    }

    private suspend fun body(n: Long): BlockBody {
        recent?.let { (number, body) -> if (number == n) return body }
        return read(n).also { recent = n to it }
    }
}

private fun PulledRow.shown() = ListRow(uuid, label, version, version, data)

private fun ownRow(uuid: String, run: Run) = run.at().let { ListRow(uuid, it.label, run.version, run.trunk, it.data) }

/**
 * Compares by code point, as the contract asks. Java compares halves of surrogate pairs, which stand below the
 * last characters of a single half (U+E000 to U+FFFF) although what they mean stands above.
 */
internal fun compareCodePoints(a: String, b: String): Int {
    val at = (0 until minOf(a.length, b.length)).firstOrNull { a[it] != b[it] } ?: return a.length - b.length
    return rank(a[at]) - rank(b[at])
}

private fun rank(c: Char) = if (c.isSurrogate()) c.code + 0x10000 else c.code

private fun fold(s: String): String = Normalizer.normalize(s, Normalizer.Form.NFC).lowercase()
