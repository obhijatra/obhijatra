// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

/** Into so many parts a [Snapshot] is divided. With 10,000 records a change copies about 40 of them. */
private const val PARTS = 256

/**
 * A map that never changes. [with] makes another one, which shares with this one all that stays the same. So a
 * screen can go on with what it has while the store changes, and one change costs the same with ten records as with
 * ten thousand. In no particular order.
 */
internal class Snapshot<V : Any> private constructor(private val parts: Array<Map<String, V>>, override val size: Int) :
    AbstractMap<String, V>() {
    constructor() : this(Array(PARTS) { emptyMap() }, 0)

    override val entries: Set<Map.Entry<String, V>> = object : AbstractSet<Map.Entry<String, V>>() {
        override val size get() = this@Snapshot.size

        override fun iterator() = parts.asSequence().flatMap { it.entries }.iterator()
    }

    override fun get(key: String): V? = parts[partOf(key)][key]

    override fun containsKey(key: String): Boolean = key in parts[partOf(key)]

    /** With these values in the place of those with the same keys. Null takes one away. */
    fun with(changes: Map<String, V?>): Snapshot<V> {
        if (changes.isEmpty()) return this
        val next = parts.copyOf()
        var count = size
        for ((n, some) in changes.entries.groupBy { partOf(it.key) }) {
            val part = HashMap(parts[n])
            for ((key, value) in some) if (value == null) part.remove(key) else part[key] = value
            count += part.size - parts[n].size
            next[n] = part
        }
        return Snapshot(next, count)
    }

    /** Quick for two of which one was made from the other: most parts are the same object then. */
    override fun equals(other: Any?): Boolean =
        if (other is Snapshot<*>) size == other.size && parts.contentEquals(other.parts) else super.equals(other)

    override fun hashCode(): Int = super.hashCode()

    private fun partOf(key: String): Int = key.hashCode().let { it xor (it ushr 16) } and (PARTS - 1)
}

/**
 * Values by their ID, and together with all that belong to the same group. Like a [Snapshot] it never changes, and
 * [with] makes another one.
 */
internal class Shelf<V : Any> private constructor(
    private val group: (V) -> String,
    private val order: Comparator<V>,
    private val all: Snapshot<V>,
    val groups: Snapshot<List<V>>
) {
    constructor(group: (V) -> String, order: Comparator<V>) : this(group, order, Snapshot(), Snapshot())

    val size: Int get() = all.size

    /** In no particular order. */
    val values: Collection<V> get() = all.values

    operator fun get(id: String): V? = all[id]

    /** Those of one group, in order. */
    fun of(group: String): List<V> = groups[group].orEmpty()

    /** With these values in the place of those with the same IDs. Null takes one away. */
    fun with(changes: Map<String, V?>): Shelf<V> {
        if (changes.isEmpty()) return this
        val touched = HashMap<String, MutableList<V>>()

        fun members(value: V) = group(value).let { name -> touched.getOrPut(name) { of(name).toMutableList() } }
        for ((id, value) in changes) {
            all[id]?.let { old -> members(old).removeAll { it === old } }
            if (value != null) members(value) += value
        }
        val next = touched.mapValues { (_, members) -> members.sortedWith(order).ifEmpty { null } }
        return Shelf(group, order, all.with(changes), groups.with(next))
    }
}
