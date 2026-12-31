// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.isWholeText
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class RowsTest {
    private fun row(n: Int, label: String = "Person $n of Village ${n % 700}", data: Map<String, String>? = null) =
        PulledRow(
            id = "row-${n.toString().padStart(6, '0')}",
            uuid = "name-$n",
            label = label,
            version = 1,
            data = data ?: mapOf(
                "age" to "${20 + n % 60}",
                "village" to "Village ${n % 700}",
                "note" to "Note \"$n\", with a comma"
            )
        )

    private suspend fun Vault.page(put: List<PulledRow>, gone: List<String> = emptyList(), list: String = "list-1") {
        val blocks = db.read { Meta.pull.get(it) } ?: PullState()
        val made = rows.prepare(blocks.nextBlock, 1, if (put.isEmpty()) emptyMap() else mapOf(list to put), gone)
        db.write { tx ->
            rows.put(tx, made)
            Meta.pull.put(tx, blocks.copy(whole = true, nextBlock = made.next))
        }
    }

    private suspend fun Vault.csvOf(list: String, properties: List<String>) =
        rows.csv(list, properties).use { it.readBytes() }.decodeToString()

    @Test
    fun `a list shows the newest copy of each row`() = onPhone {
        vault.page(listOf(row(1), row(2), row(3)))
        vault.page(listOf(row(2, "changed", mapOf("age" to "33")).copy(version = 2), row(4)))
        vault.page(emptyList(), listOf("row-000003", "unknown"))
        vault.page(listOf(row(1, "elsewhere")), list = "list-2")
        val view = vault.rows.list("list-1")
        assertEquals(listOf("name-1", "name-4", "name-2"), view.uuids())
        assertEquals(3, view.size)
        assertFalse(view.has("name-3"))
        assertNull(view.get("name-3"))
        assertEquals(ListRow("name-2", "changed", 2, 2, mapOf("age" to "33")), vault.rows.row("list-1", "name-2"))
        assertEquals(listOf(RowName("name-1", "Person 1 of Village 1")), view.find("person 1"))
        vault.page(listOf(row(3, "back again")))
        assertEquals("back again", vault.rows.row("list-1", "name-3")?.label)
        assertEquals(0, vault.rows.list("unknown").size)
        assertNull(vault.rows.row("unknown", "name-1"))
    }

    @Test
    fun `a list is written as the CSV file that forms expect`() = onPhone {
        vault.page(
            listOf(
                row(2, "\u09b0\u09b9\u09bf\u09ae\u09be", mapOf("age" to "5")),
                row(1),
                row(3, data = mapOf("village" to "line\nbreak"))
            )
        )
        val csv = vault.csvOf("list-1", listOf("age", "village"))
        val branch = checkNotNull(Regex(",1,1,([0-9a-f-]{36}),").find(csv)).groupValues[1]
        assertTrue(Regex("[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-a[0-9a-f]{3}-[0-9a-f]{12}").matches(branch))
        val expected = listOf(
            "name,label,__version,__trunkVersion,__branchId,age,village",
            "name-1,Person 1 of Village 1,1,1,$branch,21,Village 1",
            "name-3,Person 3 of Village 3,1,1,$branch,,\"line\nbreak\"",
            "name-2,\u09b0\u09b9\u09bf\u09ae\u09be,1,1,$branch,5,",
            ""
        )
        assertEquals(expected.joinToString("\r\n"), csv)
        assertTrue("\"Note \"\"1\"\", with a comma\"" in vault.csvOf("list-1", listOf("note")))
        assertTrue("\r\nname-1,Person 1 of Village 1,1,1,$branch,\r\n" in vault.csvOf("list-1", listOf("unknown")))
        assertEquals("name,label,__version,__trunkVersion,__branchId,\"a,b\"\r\n", vault.csvOf("empty", listOf("a,b")))
    }

    @Test
    fun `rows are ordered by label and then by ID, by the numbers of their characters`() = onPhone {
        val labels = listOf("b", "a", "Z", "", "a", "\ud83c\udf3e", "\uffee", "ab")
        vault.page(labels.mapIndexed { i, label -> row(9 - i, label) })
        // The emoji has the largest number, although its first half looks smaller to Java.
        val expected = listOf("6", "7", "5", "8", "2", "9", "3", "4")
        assertEquals(expected, vault.rows.list("list-1").uuids().map { it.removePrefix("name-") })
    }

    @Test
    fun `rows are ordered by the alphabet when a letter has a dot below`() = onPhone {
        // Ra, sha: Rashed, Rayhan, Rana, Rayna. The letter with the dot stands before sha, however it is typed.
        val names = listOf(
            "\u09b0\u09be\u09b6\u09c7\u09a6",
            "\u09b0\u09be\u09df\u09b9\u09be\u09a8",
            "\u09b0\u09be\u09a8\u09be",
            "\u09b0\u09be\u09af\u09bc\u09a8\u09be"
        )
        vault.page(names.mapIndexed { i, label -> row(i, label) })
        val view = vault.rows.list("list-1")
        assertEquals(listOf(2, 3, 1, 0), view.uuids().map { it.removePrefix("name-").toInt() })
        // Each is shown as it came, and found by either way of typing the letter.
        assertEquals(names.toSet(), view.find("").map { it.label }.toSet())
        for (typed in listOf("\u09df", "\u09af\u09bc")) {
            assertEquals(listOf("name-3", "name-1"), view.find(typed).map { it.uuid })
        }
    }

    @Test
    fun `text is found whatever its case, in any script and way of writing an accent`() = onPhone {
        val labels = listOf("Zo\u00eb", "\u0415\u043b\u0435\u043d\u0430", "\u09b0\u09b9\u09bf\u09ae\u09be")
        vault.page(labels.mapIndexed { i, label -> row(i + 1, label) })
        val view = vault.rows.list("list-1")
        val found = listOf("ZOE\u0308", "\u0435\u041b\u0415", "\u09b9\u09bf\u09ae", "x").map { text ->
            view.find(text).map { it.uuid }
        }
        assertEquals(listOf(listOf("name-1"), listOf("name-2"), listOf("name-3"), emptyList()), found)
        assertEquals(2, view.find("", limit = 2).size)
    }

    @Test
    fun `lists stay small although they change often`() = onPhone {
        vault.page((0 until 1500).map { row(it) })
        for (i in 0 until 40) {
            vault.page(listOf(row(i, "changed $i").copy(version = 2)), listOf(row(1000 + i).id))
            vault.rows.tidy()
        }
        // One that was removed and came back must not be removed again by tidying.
        vault.page(listOf(row(1000, "back")))
        vault.rows.tidy()
        val (blocks, indexes, bodies) = vault.db.read { tx ->
            listOf("blocks", "block_indexes", "block_bodies").map { table ->
                tx.query("SELECT list, n FROM $table ORDER BY list, n") { it.text(0) to it.long(1) }
            }
        }
        assertTrue("${blocks.size} blocks", blocks.size < 30)
        assertEquals(blocks, indexes)
        assertEquals(blocks.filter { it.first.isNotEmpty() }, bodies)
        val view = vault.rows.list("list-1")
        assertEquals(1500 - 39, view.size)
        val labels = listOf(39, 40, 1000, 1001).map { view.get("name-$it")?.label }
        assertEquals(listOf("changed 39", "Person 40 of Village 40", "back", null), labels)
    }

    @Test
    fun `a list that was opened before it was tidied still finds its rows`() = onPhone {
        repeat(14) { vault.page(listOf(row(it))) }
        val before = vault.rows.list("list-1")
        // Not even when the list was kept by the store.
        assertSame(before, vault.rows.list("list-1"))
        vault.rows.tidy()
        assertEquals(1, vault.db.read { Tables.blocks.count(it) })
        assertEquals("Person 5 of Village 5", vault.rows.row("list-1", "name-5")?.label)
        assertEquals(14, before.size)
    }

    @Test
    fun `memory can be given back at any time`() = onPhone {
        vault.page(listOf(row(1)))
        val view = vault.rows.list("list-1")
        vault.trim()
        val again = vault.rows.list("list-1")
        assertTrue(again !== view)
        assertEquals(1, view.size)
        vault.lock()
        vault.trim()
    }

    @Test
    fun `whole lists come and go`() = onPhone {
        vault.page(listOf(row(1)))
        vault.page(listOf(row(2)), list = "list-2")
        vault.db.write { vault.rows.drop(it, "list-1") }
        assertEquals(listOf(0, 1), listOf("list-1", "list-2").map { vault.rows.list(it).size })
        vault.pull(Pulled(mapOf("list-1" to listOf(row(3)))), whole = true)
        vault.pull(Pulled(mapOf("list-1" to listOf(row(4)))), whole = true)
        assertEquals(listOf("name-4"), vault.rows.list("list-1").uuids())
        assertEquals(0, vault.rows.list("list-2").size)
        assertEquals(1, vault.db.read { Tables.blockIndexes.files(it).size })
    }

    @Test
    fun `a list may have 100,000 rows`() = onPhone(timeout = 5.minutes) {
        val total = 100_000
        val times = LinkedHashMap<String, Long>()

        suspend fun <T> timed(what: String, work: suspend () -> T): T {
            val start = System.nanoTime()
            return work().also { times[what] = (System.nanoTime() - start) / 1_000_000 }
        }
        timed("store") { for (n in 0 until total step 1000) vault.page((n until n + 1000).map { row(it) }) }
        reopen()
        val view = timed("open") { vault.rows.list("list-1") }
        assertEquals(total, view.size)
        assertEquals("name-34567", timed("get") { view.get("name-34567") }?.uuid)
        assertEquals(142, timed("find") { view.find("village 699", 1000) }.size)
        var lines = 0
        var last = ""
        timed("csv") {
            vault.rows.csv("list-1", listOf("age", "village", "note")).bufferedReader().useLines { all ->
                for (line in all) {
                    lines++
                    if (lines > 1 && !line.startsWith("name-")) error(line)
                    last = line
                }
            }
        }
        assertEquals(total + 1, lines)
        assertTrue(isWholeText(last) && last.startsWith("name-99999,Person 99999 "))
        timed("tidy") { vault.rows.tidy() }
        // Not a promise about phones, but none of it may grow out of all proportion.
        assertTrue("$times", times.values.all { it < 30_000 })
    }
}
