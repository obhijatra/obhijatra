// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.sync.OAK
import io.github.obhijatra.app.sync.device.sync.PALM
import io.github.obhijatra.app.sync.device.sync.ShownRow
import io.github.obhijatra.app.sync.device.sync.newTree
import io.github.obhijatra.app.sync.device.sync.newTreeForm
import io.github.obhijatra.app.sync.device.sync.visit
import io.github.obhijatra.app.sync.device.sync.visitForm
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private const val DAY = 24 * 3_600_000L

/**
 * Shared lists while there is no connection: a tree that was registered this morning can be chosen in the form for
 * visits this afternoon. What this phone changed stays on top of the version it was made on, and is taken off when
 * the server has dealt with all of it.
 */
class OwnChangesTest {
    private fun tree(row: String, label: String, height: String, version: Long = 1) =
        PulledRow("id-of-$row", row, label, version, mapOf("tree_name" to label, "height" to height))

    private fun rows(vararg rows: PulledRow) = Pulled(mapOf("list-1" to rows.toList()))

    private val list =
        """{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name","height"]}"""
    private val everything = Pulled(
        mapOf("list-1" to listOf(tree(OAK, "Oak", "12"))),
        objects = listOf(Triple("list", "list-1", list))
    )

    private fun withTrees(test: suspend Place.() -> Unit) = onPhone {
        vault.addForm("new", newTreeForm, MAY_EDIT)
        val attachments = """{"attachments":[{"name":"trees.csv","list":"list-1"}]}"""
        vault.addForm("visit", visitForm, json(MAY_EDIT).with(attachments).toString())
        vault.pull(everything)
        test()
    }

    /** The rows of the table that the form for visits gets, without the names of the columns. */
    private suspend fun Place.table(): List<List<String>> {
        val csv = checkNotNull(vault.library.attachment("visit-v1", "Trees.CSV")).use { it.readBytes() }
        val lines = csv.decodeToString().trimEnd().split("\r\n")
        assertEquals("name,label,__version,__trunkVersion,__branchId,tree_name,height", lines.first())
        return lines.drop(1).map { it.split(",") }
    }

    /** The same without the ID of the run of changes. */
    private suspend fun Place.plain() = table().map { (it.take(4) + it.drop(5)).joinToString(",") }

    /** What the form shows of a tree now, and what a record says about it later. */
    private suspend fun Place.shownOf(tree: String): ShownRow =
        table().first { it[0] == tree }.let { ShownRow(it[2], it[3], it[4]) }

    private suspend fun Place.registers(tree: String, name: String, height: String, corrects: String? = null) =
        vault.finish(vault.newDraft("new", "new-v1", newTree(tree, name, height), corrects = corrects))

    /** Finishes a visit to a tree, filled in with the table as it is now or as it was earlier. */
    private suspend fun Place.visits(
        tree: String,
        height: String,
        shown: ShownRow? = null,
        corrects: String? = null
    ): PackageRow {
        val xml = visit(tree, height, shown ?: shownOf(tree))
        return vault.finish(vault.newDraft("visit", "visit-v1", xml, corrects = corrects))
    }

    /** The office tells about a record. */
    private fun item(p: PackageRow, lists: String, id: String = "item-${p.seq}") = Triple(
        "submission",
        id,
        """{"instance":"${p.instance}","form":"${p.form}","state":"received","note":"","revision":1,"lists":"$lists"}"""
    )

    private fun items(vararg items: Triple<String, String, String>) = Pulled(objects = items.toList())

    // ---- Without a connection ----

    @Test
    fun `lists have what this phone registered, also after the app was closed`() = withTrees {
        registers(PALM, "Palm", "3")
        val before = shownOf(OAK).branch
        visits(PALM, "4")
        visits(OAK, "13")
        visits(OAK, "14")
        val now = listOf("$OAK,Oak,3,1,Oak,14", "$PALM,Palm 3 m,2,,Palm,4")
        assertEquals(now, plain())
        val branches = table().map { it[4] }
        assertEquals(2, branches.toSet().size)
        // The first change carries the name of its run already.
        assertEquals(before, branches[0])
        reopen()
        assertEquals(now, plain())
        // It is the same run of changes until the server has dealt with it.
        assertEquals(branches, table().map { it[4] })
        val view = vault.rows.list("list-1")
        assertEquals(2 to true, view.size to view.has(PALM))
        assertEquals(listOf(RowName(PALM, "Palm 3 m")), view.find("palm"))
        val palm = ListRow(PALM, "Palm 3 m", 2, 0, mapOf("tree_name" to "Palm", "height" to "4"))
        assertEquals(palm, vault.rows.row("list-1", PALM))
    }

    @Test
    fun `lists do not change for a draft, nor for a list of another project`() = withTrees {
        vault.newDraft("new", "new-v1", newTree(PALM, "Palm", "3"))
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
        vault.addForm("new", newTreeForm, """{"project":"project-2","version_id":"new-v2"}""")
        vault.finish(vault.newDraft("new", "new-v2", newTree(PALM, "Palm", "3")))
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
    }

    @Test
    fun `two visits that were begun side by side count as one step`() = withTrees {
        val shown = shownOf(OAK)
        visits(OAK, "13", shown)
        // The next form cannot tell the two apart, and the server compares both with version 1.
        visits(OAK, "14", shown)
        assertEquals(listOf("$OAK,Oak,2,1,Oak,14"), plain())
    }

    @Test
    fun `a change that was made on a row which is not shown here is not shown`() = withTrees {
        visits(OAK, "13", ShownRow("7", "7", "b"))
        visits(PALM, "13", ShownRow("1", "1", "b"))
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
        visits(OAK, "14")
        visits(OAK, "99", ShownRow("2", "1", "of another phone"))
        assertEquals(listOf("$OAK,Oak,2,1,Oak,14"), plain())
    }

    // ---- Corrections ----

    @Test
    fun `a correction changes no row that the record has changed before, whatever revision did it`() = withTrees {
        val first = visits(OAK, "13")
        val second = visits(OAK, "99", corrects = first.record)
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        visits(OAK, "98", corrects = second.record)
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        // Another record may, of course.
        visits(OAK, "14")
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
    }

    @Test
    fun `a correction counts for any other row, once`() = withTrees {
        val xml = newTree(PALM, "Palm", "3", create = "0")
        val first = vault.finish(vault.newDraft("new", "new-v1", xml))
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
        // The person had said that the tree is not to be kept, and corrects this.
        val second = registers(PALM, "Palm", "3", corrects = first.record)
        val now = listOf("$OAK,Oak,1,1,Oak,12", "$PALM,Palm 3 m,1,,Palm,3")
        assertEquals(now, plain())
        registers(PALM, "Date palm", "5", corrects = second.record)
        assertEquals(now, plain())
    }

    // ---- With a server ----

    @Test
    fun `a change stays on the version it was made on until the server has dealt with it`() = withTrees {
        val first = visits(OAK, "13")
        // Somebody else changes the row, and the server cannot take the record yet.
        vault.pull(rows(tree(OAK, "Old oak", "12", 2)))
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        // The next visit goes on from what is shown, not from what is stored.
        val branch = shownOf(OAK).branch
        val second = visits(OAK, "14")
        assertEquals(ShownRow("3", "1", branch), shownOf(OAK))
        vault.received(first)
        vault.received(second)
        val waiting = items(item(first, "waiting"), item(second, "waiting"))
        vault.pull(waiting)
        vault.pull()
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
        // Not even a complete state takes away what waits for a person at the office.
        val whole = listOf(Triple("list", "list-1", list), item(first, "waiting"), item(second, "waiting"))
        vault.pull(Pulled(mapOf("list-1" to listOf(tree(OAK, "Old oak", "12", 2))), objects = whole), whole = true)
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
        vault.pull(
            Pulled(
                mapOf("list-1" to listOf(tree(OAK, "Old oak", "14", 4))),
                objects = listOf(item(first, "done"), item(second, "done"))
            )
        )
        assertEquals(listOf("$OAK,Old oak,4,4,Old oak,14"), plain())
        assertNotEquals(branch, shownOf(OAK).branch)
    }

    @Test
    fun `changes go when all of them are dealt with, and not piece by piece`() = withTrees {
        val first = visits(OAK, "13")
        val second = visits(OAK, "14")
        vault.received(first)
        vault.pull(items(item(first, "done")))
        vault.pull(rows(tree(OAK, "Oak", "13", 2)))
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
        vault.received(second)
        // What the server made of the second one comes with the row, or is nothing.
        vault.pull(items(item(second, "done")))
        assertEquals(listOf("$OAK,Oak,2,2,Oak,13"), plain())
    }

    @Test
    fun `a change does not go by a pull that came before the receipt`() = withTrees {
        val made = registers(PALM, "Palm", "3")
        // The server has the record, and its item comes with the same exchange, but the receipt got lost.
        val news = Pulled(mapOf("list-1" to listOf(tree(PALM, "Palm 3 m", "3"))), objects = listOf(item(made, "done")))
        vault.pull(news)
        // The row is here, and so is the change: it is the same row, once.
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12", "$PALM,Palm 3 m,1,,Palm,3"), plain())
        vault.received(made, "duplicate")
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12", "$PALM,Palm 3 m,1,,Palm,3"), plain())
        vault.pull()
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12", "$PALM,Palm 3 m,1,1,Palm 3 m,3"), plain())
    }

    @Test
    fun `a change goes when the server does not have the record any more`() = withTrees {
        val made = registers(PALM, "Palm", "3").also { vault.received(it) }
        val seen = visits(OAK, "13").also { vault.received(it) }
        vault.pull(items(item(made, "waiting"), item(seen, "waiting")))
        vault.pull()
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13", "$PALM,Palm 3 m,1,,Palm,3"), plain())
        // One was deleted by a person at the office. The other is missing after a complete state.
        vault.pull(Pulled(gone = listOf("submission" to "item-${made.seq}")))
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        vault.pull(everything, whole = true)
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
    }

    @Test
    fun `a change goes when the record is refused for good, and stays while the form is only unknown`() = withTrees {
        vault.received(visits(OAK, "13"), "rejected", "unknown_form")
        vault.pull()
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        vault.received(registers(PALM, "Palm", "3"), "rejected", "bad_package")
        vault.pull()
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        assertEquals(2, vault.records.list(RecordSummary.State.ATTENTION).size)
    }

    @Test
    fun `a change stays when the server says that the row is gone, until it has dealt with the change`() = withTrees {
        val seen = visits(OAK, "13").also { vault.received(it) }
        vault.pull(items(item(seen, "waiting")))
        vault.pull(Pulled(goneRows = listOf("id-of-$OAK")))
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        vault.pull(items(item(seen, "done")))
        assertEquals(emptyList<String>(), plain())
        // A change of a row that is not there does not bring it back.
        visits(OAK, "14", ShownRow("1", "1", "b"))
        assertEquals(emptyList<String>(), plain())
    }

    @Test
    fun `a receipt can come while the store is locked`() = withTrees {
        val seen = visits(OAK, "13")
        reopen(unlock = false)
        vault.received(seen)
        vault.unlock(GOOD_PIN)
        val news = Pulled(mapOf("list-1" to listOf(tree(OAK, "Oak", "15", 2))), objects = listOf(item(seen, "done")))
        vault.pull(news)
        assertEquals(listOf("$OAK,Oak,2,2,Oak,15"), plain())
    }

    @Test
    fun `a change goes also when the record itself was deleted here before`() = withTrees {
        val seen = visits(OAK, "13").also { vault.received(it) }
        vault.pull(items(item(seen, "waiting")))
        phone.sleep(31 * DAY)
        vault.records.purge()
        assertEquals(0, vault.records.list(RecordSummary.State.SENT).size)
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        vault.pull(items(item(seen, "done")))
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
    }

    @Test
    fun `the name of a run changes with the version it lies on and with every run that ended`() {
        val (a, b) = listOf("0".repeat(64), "f".repeat(64)).map(::Branches)
        val names = listOf(a.of(0), a.of(1), a.of(2), b.of(0), b.of(1))
        assertEquals(5, names.toSet().size)
        assertTrue(names.all { Regex("[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-a[0-9a-f]{3}-[0-9a-f]{12}").matches(it) })
    }
}
