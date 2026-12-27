// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

/**
 * The rows of one list as the server has sent them, without what this phone's own records change. It has the names of
 * all rows in memory and the values of a thousand.
 *
 * A row is known by its place: the number that it has when all blocks are laid end to end.
 */
internal class PulledRows(
    val blocks: List<BlockRow>,
    private val indexes: List<BlockIndex>,
    private val read: suspend (n: Long) -> BlockBody
) {
    /** The place of the first row of each block. */
    private val starts = IntArray(blocks.size + 1)

    /** Where the newest copy of each row is, by its ID in forms. */
    private val places = HashMap<String, Int>()

    /** Places in order: the newest copy by the server's ID. */
    private val live: IntArray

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

    val size: Int get() = places.size

    /** Every place is below this. */
    val end: Int get() = starts.last()

    /** All rows in the order of [byLabel]. */
    val names: List<RowName> by lazy {
        places.mapTo(ArrayList(places.size)) { (uuid, place) -> RowName(uuid, labelAt(place)) }
            .apply { sortWith(byLabel) }
    }

    operator fun contains(uuid: String): Boolean = uuid in places

    fun placeOf(uuid: String): Int = places.getValue(uuid)

    fun placeOrEnd(uuid: String): Int = places[uuid] ?: end

    suspend fun get(uuid: String): PulledRow? = places[uuid]?.let { rowAt(it) }

    /** The row as the server had it at this version, if a copy of that is still here. */
    suspend fun at(uuid: String, version: Long): Shown? {
        // Mostly it is the newest copy, which needs no search.
        get(uuid)?.let { if (it.version == version) return Shown(it.label, version, it.data) }
        for (block in blocks.indices.reversed()) {
            val index = indexes[block]
            if (blocks[block].list.isEmpty()) continue
            val at = index.id.indices.firstOrNull { index.uuidAt(it) == uuid } ?: continue
            val row = rowAt(starts[block] + at)
            if (row.version == version) return Shown(row.label, version, row.data)
        }
        return null
    }

    /** Hands out every row that counts, block by block, so that never more than one block is decrypted at a time. */
    suspend fun each(work: (place: Int, row: PulledRow) -> Unit) {
        for ((block) in usage()) for (place in liveIn(block.n)) work(place, rowAt(place))
    }

    /** How many rows of each block still count. */
    fun usage(): List<Usage> = blocks.filter { it.list.isNotEmpty() }.map { Usage(it, liveIn(it.n).size) }

    data class Usage(val block: BlockRow, val live: Int)

    /** The rows of one block that still count, as the server sent them. */
    suspend fun liveRowsOf(n: Long): List<PulledRow> = liveIn(n).map { rowAt(it) }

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
