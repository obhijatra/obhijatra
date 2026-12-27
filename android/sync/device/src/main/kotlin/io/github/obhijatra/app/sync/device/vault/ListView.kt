// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.text.forSearch
import io.github.obhijatra.app.core.text.withDotsApart
import java.io.InputStream

/** A row in a list to choose from. */
data class RowName(val uuid: String, val label: String) {
    /** The label as it is put in order. Mostly that is the label itself, so that it is not in memory twice. */
    internal val spelled: String = withDotsApart(label).let { if (it == label) label else it }
}

/**
 * Ordered by label and then by ID, so that every phone has the same order. In NFC, ড় comes right after ড; the one sign
 * that a label is kept with stands behind the whole alphabet.
 */
internal val byLabel = Comparator<RowName> { a, b ->
    compareCodePoints(a.spelled, b.spelled).takeIf { it != 0 } ?: compareCodePoints(a.uuid, b.uuid)
}

/**
 * One list as it was when it was opened: what the server has sent, and in place of that this phone's own changes. It
 * has the names of all rows in memory, so nobody keeps it for longer than a screen is shown.
 */
class ListView internal constructor(
    internal val pulled: PulledRows,
    /** This phone's own changes, which hide what the server has. */
    internal val runs: OwnRuns
) {
    val size: Int by lazy { pulled.size + runs.all.keys.count { it !in pulled } }

    private val names: List<RowName> by lazy {
        val own = runs.all.map { (uuid, run) -> RowName(uuid, run.at().label) }.sortedWith(byLabel)
        merge(pulled.names.asSequence().filter { it.uuid !in runs.all }.iterator(), own)
    }

    /** Puts the few of [own] in among all [others]; both are in order. */
    private fun merge(others: Iterator<RowName>, own: List<RowName>): List<RowName> {
        val all = ArrayList<RowName>(size)
        var next = 0
        for (name in others) {
            while (next < own.size && byLabel.compare(own[next], name) < 0) all += own[next++]
            all += name
        }
        return all.apply { addAll(own.subList(next, own.size)) }
    }

    fun has(uuid: String): Boolean = uuid in pulled || uuid in runs

    suspend fun get(uuid: String): ListRow? = runs[uuid]?.let { ownRow(uuid, it) } ?: pulled.get(uuid)?.shown()

    /**
     * Rows whose label contains the text, whatever its case, in the order of the list. Takes a while in a long
     * list, like [uuids], so neither is called on the main thread.
     */
    fun find(text: String, limit: Int = 50): List<RowName> {
        val wanted = forSearch(text)
        return names.asSequence().filter { wanted in forSearch(it.label) }.take(limit).toList()
    }

    /** The IDs of all rows, in the order of the list. */
    fun uuids(): List<String> = names.map { it.uuid }

    /**
     * The list as the CSV file that forms expect (contracts/osp-v1.md, "Shared lists"). Values are decrypted
     * block by block, so only the text itself is in memory at the end.
     */
    internal suspend fun csv(properties: List<String>, branches: Branches): InputStream {
        val lines = SortedLines(pulled.end + runs.all.size)

        fun add(place: Int, r: ListRow, branch: String) {
            val trunk = if (r.trunk > 0) r.trunk.toString() else ""
            val first = listOf(r.uuid, r.label, r.version.toString(), trunk, branch.ifEmpty { branches.of(r.trunk) })
            lines.add(place, first + properties.map { r.data[it].orEmpty() })
        }
        pulled.each { place, row -> if (row.uuid !in runs.all) add(place, row.shown(), "") }
        // Rows of this phone's own get places after all others.
        val own = runs.all.entries.withIndex().associate { (i, entry) -> entry.key to pulled.end + i }
        for ((uuid, run) in runs.all) add(own.getValue(uuid), ownRow(uuid, run), run.branch)
        val head = listOf("name", "label", "__version", "__trunkVersion", "__branchId") + properties
        return lines.read(head, names.asSequence().map { own[it.uuid] ?: pulled.placeOf(it.uuid) })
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
