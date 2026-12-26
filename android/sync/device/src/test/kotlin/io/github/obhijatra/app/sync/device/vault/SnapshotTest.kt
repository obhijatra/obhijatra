// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import kotlin.random.Random
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class SnapshotTest {
    private val dice = Random(7)

    private fun changes(most: Int) =
        List(dice.nextInt(most)) { "${dice.nextInt(500)}" to dice.nextInt(1000).takeIf { it > 300 } }.toMap()

    @Test
    fun `it says the same as an ordinary map after any changes`() {
        val expected = HashMap<String, Int>()
        var snapshot = Snapshot<Int>()
        repeat(500) {
            val changes = changes(20)
            changes.forEach { (key, value) -> if (value == null) expected -= key else expected[key] = value }
            snapshot = snapshot.with(changes)
            assertEquals(expected.size, snapshot.size)
        }
        assertEquals(expected, snapshot)
        assertEquals(snapshot, expected)
        assertEquals(expected.hashCode(), snapshot.hashCode())
        assertEquals(expected.keys, snapshot.keys)
        assertEquals(expected.values.sorted(), snapshot.values.sorted())
        for (key in 0..500) {
            assertEquals(expected["$key"], snapshot["$key"])
            assertEquals("$key" in expected, "$key" in snapshot)
        }
    }

    @Test
    fun `what somebody has got does not change any more`() {
        val first = Snapshot<Int>().with(mapOf("a" to 1, "b" to 2))
        val second = first.with(mapOf("a" to null, "b" to 3, "c" to 4))
        assertEquals(mapOf("a" to 1, "b" to 2), first)
        assertEquals(mapOf("b" to 3, "c" to 4), second)
        assertSame(second, second.with(emptyMap()))
    }

    @Test
    fun `two are the same when the same is in them, however it got there`() {
        val first = Snapshot<Int>().with(mapOf("a" to 1, "b" to 2))
        val other = Snapshot<Int>().with(mapOf("b" to 5)).with(mapOf("a" to 1, "b" to 2, "c" to 1))
        assertNotEquals(first, other)
        assertEquals(first, other.with(mapOf("c" to null)))
        assertNotEquals(first, first.with(mapOf("a" to 2)))
        assertFalse(first.equals(null))
    }

    private data class Word(val id: String, val length: Int, val place: Int)

    @Test
    fun `a shelf keeps those of a group together and in order, wherever they move`() {
        var shelf = Shelf<Word>({ "${it.length}" }, compareBy({ it.place }, { it.id }))
        val expected = HashMap<String, Word>()
        repeat(300) {
            val changes = List(dice.nextInt(5)) {
                val id = "${dice.nextInt(60)}"
                id to if (dice.nextInt(4) == 0) null else Word(id, dice.nextInt(9), dice.nextInt(5))
            }.toMap()
            changes.forEach { (id, word) -> if (word == null) expected -= id else expected[id] = word }
            shelf = shelf.with(changes)
        }
        assertTrue(expected.size > 20)
        assertEquals(expected.size, shelf.size)
        assertEquals(expected.values.toSet(), shelf.values.toSet())
        val groups = expected.values.groupBy { "${it.length}" }
            .mapValues { (_, words) -> words.sortedWith(compareBy({ it.place }, { it.id })) }
        assertEquals(groups, shelf.groups)
        for ((id, word) in expected) assertEquals(word, shelf[id])
        assertNull(shelf["none"])
        assertEquals(emptyList<Word>(), shelf.of("none"))
        // An empty group is not a group.
        assertEquals(emptyMap<String, Any>(), shelf.with(expected.mapValues { null }).groups)
    }
}
