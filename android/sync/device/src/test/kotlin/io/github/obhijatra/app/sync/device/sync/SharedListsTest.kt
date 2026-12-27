// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.ListRow
import io.github.obhijatra.app.sync.device.vault.json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Shared lists while there is no connection: a tree that was registered this morning can be chosen in the form for
 * visits this afternoon. What this phone changed stays on top of the version it was made on, and is taken off when
 * the server has dealt with all of it.
 */
class SharedListsTest {
    private fun MadeUpServer.putTree(row: String, label: String, height: String, version: Int = 1) = put(
        "entity",
        "id-of-$row",
        json(
            """{"list":"list-1","uuid":"$row","label":"$label","version":$version,"owner":"",
                "data":{"tree_name":"$label","height":"$height"}}"""
        )
    )

    private fun amongTrees(keepDays: Int = 30, test: suspend Field.() -> Unit) = atWork({
        val list = """{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name","height"]}"""
        put("list", "list-1", json(list))
        putTree(OAK, "Oak", "12")
        val settings = """{"auto_send":true,"keep_sent_days":$keepDays,"allow_edit_sent":true}"""
        addForm("new", """{"name":"New tree","settings":$settings}""", newTreeForm)
        val attachments = """[{"name":"trees.csv","list":"list-1"}]"""
        addForm("visit", """{"name":"Visit a tree","attachments":$attachments}""", visitForm)
    }, test = test)

    /** The rows of the table that the form for visits gets, without the names of the columns. */
    private suspend fun Field.table(): List<List<String>> {
        val csv = checkNotNull(vault.library.attachment("visit-v1", "trees.csv")).use { it.readBytes() }
        val lines = csv.decodeToString().trimEnd().split("\r\n")
        assertEquals("name,label,__version,__trunkVersion,__branchId,tree_name,height", lines.first())
        return lines.drop(1).map { it.split(',') }
    }

    /** The same without the ID of the run of changes. */
    private suspend fun Field.plain() = table().map { row -> (row.take(4) + row.drop(5)).joinToString(",") }

    /** What the form shows of a tree now, and what a record says about it later. */
    private suspend fun Field.shownOf(tree: String): ShownRow {
        val row = table().find { it.first() == tree } ?: return ShownRow("", "", "")
        return ShownRow(row[2], row[3], row[4])
    }

    /** Finishes a visit to a tree, filled in with the table as it is now or as it was earlier. */
    private suspend fun Field.visits(
        tree: String,
        height: String,
        shown: ShownRow? = null,
        corrects: Made? = null
    ): Made {
        val row = shown ?: shownOf(tree)
        return record("visit", corrects = corrects?.id) { visit(tree, height, row) }
    }

    private suspend fun Field.registers(
        name: String,
        height: String,
        create: String = "1",
        corrects: Made? = null
    ): Made = record("new", corrects = corrects?.id) { newTree(PALM, name, height, create) }

    // ---- Lists without a connection ----

    @Test
    fun `have what this phone registered, also after the app was closed`() = amongTrees {
        line = noNetwork
        registers("Palm", "3")
        val before = shownOf(OAK).branch
        visits(PALM, "4")
        visits(OAK, "13")
        visits(OAK, "14")
        val now = listOf("$OAK,Oak,3,1,Oak,14", "$PALM,Palm 3 m,2,,Palm,4")
        assertEquals(now, plain())
        val branches = table().map { it[4] }
        assertEquals(2, branches.toSet().size)
        // The first change carries the name of its run already.
        assertEquals(before, branches.first())
        reopen(unlock = true)
        assertEquals(now, plain())
        // It is the same run of changes until the server has dealt with it.
        assertEquals(branches, table().map { it[4] })
        val view = vault.rows.list("list-1")
        assertEquals(2 to true, view.size to view.has(PALM))
        assertEquals(listOf(PALM to "Palm 3 m"), view.find("palm").map { it.uuid to it.label })
        val palm = ListRow(PALM, "Palm 3 m", 2, 0, mapOf("tree_name" to "Palm", "height" to "4"))
        assertEquals(palm, vault.rows.row("list-1", PALM))
    }

    @Test
    fun `do not change for a draft, nor for a list of another project`() = amongTrees {
        line = noNetwork
        draft("new") { newTree(PALM, "Palm", "3") }
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
        direct()
        server.addForm("new", """{"project":"project-2"}""", newTreeForm)
        server.packages.fail = { "busy" }
        sync()
        registers("Palm", "3")
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
    }

    @Test
    fun `have the change once when two visits were begun side by side`() = amongTrees {
        line = noNetwork
        val shown = shownOf(OAK)
        visits(OAK, "13", shown)
        // The next form cannot tell the two apart, and the server compares both with version 1.
        visits(OAK, "14", shown)
        assertEquals(listOf("$OAK,Oak,2,1,Oak,14"), plain())
    }

    @Test
    fun `do not show a change that was made on a row which is not shown here`() = amongTrees {
        line = noNetwork
        visits(OAK, "13", ShownRow("7", "7", "b"))
        visits(PALM, "13", ShownRow("1", "1", "b"))
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
        visits(OAK, "14")
        visits(OAK, "99", ShownRow("2", "1", "of another device"))
        assertEquals(listOf("$OAK,Oak,2,1,Oak,14"), plain())
    }

    // ---- An edit of a record ----

    @Test
    fun `an edit changes no row that the record has changed before, whatever revision did it`() = amongTrees {
        line = noNetwork
        val first = visits(OAK, "13")
        val second = visits(OAK, "99", corrects = first)
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        visits(OAK, "98", corrects = second)
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        // Another record may, of course.
        visits(OAK, "14")
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
    }

    @Test
    fun `an edit counts for any other row, once`() = amongTrees {
        line = noNetwork
        val first = registers("Palm", "3", create = "0")
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
        // The person had said that the tree is not to be kept, and corrects this.
        val second = registers("Palm", "3", corrects = first)
        val now = listOf("$OAK,Oak,1,1,Oak,12", "$PALM,Palm 3 m,1,,Palm,3")
        assertEquals(now, plain())
        registers("Date palm", "5", corrects = second)
        assertEquals(now, plain())
    }

    /** The server judges by the same rule: only the revisions to which an edit goes back count. */
    @Test
    fun `an edit counts again when an earlier one was put aside and the record is corrected once more`() = amongTrees {
        server.putTree(PALM, "Palm", "3")
        sync()
        val first = visits(OAK, "4")
        sync()
        server.packages.quarantine = { "edit_not_allowed" }
        visits(PALM, "4", corrects = first)

        suspend fun palm() = plain().single { it.startsWith(PALM) }
        assertEquals("$PALM,Palm,2,1,Palm,4", palm())
        sync()
        server.review(first.instance, "has_issues", """{"may_edit":true,"lists":"done"}""")
        sync()
        assertEquals("$PALM,Palm,1,1,Palm,3", palm())
        server.packages.quarantine = { null }
        visits(PALM, "4", corrects = first)
        assertEquals("$PALM,Palm,2,1,Palm,4", palm())
    }

    @Test
    fun `what this phone changed stands where the alphabet has it`() = amongTrees {
        // Shal, and a tree whose name begins with a letter that has a dot below: in the alphabet it comes before.
        server.putTree(OAK, "\u09b6\u09be\u09b2", "12")
        sync()
        line = noNetwork
        registers("\u09df\u09be", "3")
        assertEquals(listOf(PALM, OAK), table().map { it.first() })
    }

    // ---- What this phone changed ----

    @Test
    fun `a change stays on the version it was made on until the server has dealt with it`() = amongTrees {
        line = noNetwork
        visits(OAK, "13")
        direct()
        // Somebody else changes the row, and the server cannot take the record yet.
        server.putTree(OAK, "Old oak", "12", 2)
        server.packages.fail = { "busy" }
        sync()
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        // The next visit goes on from what is shown, not from what is stored.
        val branch = shownOf(OAK).branch
        visits(OAK, "14")
        assertEquals(ShownRow("3", "1", branch), shownOf(OAK))
        server.packages.fail = { null }
        server.packages.lists = { "waiting" }
        repeat(2) { sync() }
        assertEquals(2 to 0, server.packages.records.size to state.unsent)
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
        // Not even a complete state takes away what waits for a person at the office.
        server.startAgain()
        sync()
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
        for (instance in server.packages.records.keys) server.review(instance, "received", """{"lists":"done"}""")
        server.putTree(OAK, "Old oak", "14", 4)
        sync()
        assertEquals(listOf("$OAK,Old oak,4,4,Old oak,14"), plain())
        assertNotEquals(branch, shownOf(OAK).branch)
    }

    @Test
    fun `changes go when all of them are dealt with, and not piece by piece`() = amongTrees {
        line = noNetwork
        val first = visits(OAK, "13")
        visits(OAK, "14")
        server.packages.fail = { m -> if (m["instance"].asText() == first.instance) null else "busy" }
        direct()
        repeat(2) { sync() }
        assertEquals(1 to 1, server.packages.records.size to state.unsent)
        server.putTree(OAK, "Oak", "13", 2)
        sync()
        assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
        server.packages.fail = { null }
        repeat(2) { sync() }
        // What the server made of the second one comes with the row, or is nothing.
        assertEquals(listOf("$OAK,Oak,2,2,Oak,13"), plain())
    }

    @Test
    fun `a change does not go by a pull that began before the receipt came`() = amongTrees {
        line = noNetwork
        registers("Palm", "3")
        direct()
        // The server has the record, and its item comes with the same exchange, but the receipt gets lost.
        var lost = true
        between(
            at("POST", "/packages") { next ->
                { r ->
                    val reply = next(r)
                    if (lost) server.putTree(PALM, "Palm 3 m", "3")
                    if (lost) answer(502) else reply
                }
            }
        )
        sync()
        assertEquals(1 to 1, server.packages.records.size to state.unsent)
        // The row is here, and so is the change: it is the same row, once.
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12", "$PALM,Palm 3 m,1,,Palm,3"), plain())
        lost = false
        repeat(2) { sync() }
        assertEquals(0, state.unsent)
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12", "$PALM,Palm 3 m,1,1,Palm 3 m,3"), plain())
    }

    @Test
    fun `a change goes when the server does not have the record any more`() = amongTrees {
        server.packages.lists = { "waiting" }
        val made = registers("Palm", "3")
        val seen = visits(OAK, "13")
        repeat(2) { sync() }
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13", "$PALM,Palm 3 m,1,,Palm,3"), plain())
        // One was deleted by a person at the office. The other is missing after a complete state.
        server.delete("submission", server.packages.itemOf(made.instance))
        sync()
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        val item = server.packages.itemOf(seen.instance)
        server.startAgain { _, id -> id == item }
        sync()
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
    }

    @Test
    fun `a change goes when the server refuses the record for good, and stays while it may take it later`() =
        amongTrees {
            for ((n, reason) in listOf("unknown_form", "not_allowed").withIndex()) {
                server.packages.reject = { reason }
                visits(OAK, "${13 + n}")
                repeat(2) { sync() }
                assertEquals(1 + n, state.attention)
                assertEquals(listOf("$OAK,Oak,${2 + n},1,Oak,${13 + n}"), plain())
            }
            server.packages.reject = { "bad_content" }
            registers("Palm", "3")
            assertEquals(2, plain().size)
            repeat(2) { sync() }
            assertEquals(3, state.attention)
            assertEquals(listOf("$OAK,Oak,3,1,Oak,14"), plain())
        }

    @Test
    fun `a change stays when the server says that the row is gone, until it has dealt with the change`() = amongTrees {
        server.packages.lists = { "waiting" }
        val made = visits(OAK, "13")
        sync()
        server.delete("entity", "id-of-$OAK")
        sync()
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        server.review(made.instance, "received", """{"lists":"done"}""")
        sync()
        assertTrue(plain().isEmpty())
        // A change of a row that is not there does not bring it back.
        visits(OAK, "14", ShownRow("1", "1", "b"))
        assertTrue(plain().isEmpty())
    }

    @Test
    fun `a receipt can come while the store is locked`() = amongTrees {
        line = noNetwork
        visits(OAK, "13")
        reopen(unlock = false)
        direct()
        sync()
        assertEquals(1, server.packages.records.size)
        pass(MINUTES)
        server.putTree(OAK, "Oak", "15", 2)
        vault.unlock(GOOD_PIN)
        sync()
        assertEquals(listOf("$OAK,Oak,2,2,Oak,15"), plain())
    }

    @Test
    fun `a change goes also when the record itself was deleted here before`() = amongTrees {
        server.packages.lists = { "waiting" }
        val made = visits(OAK, "13")
        sync()
        close()
        pass(31 * DAYS)
        openAgain(unlock = false)
        sync()
        vault.unlock(GOOD_PIN)
        sync()
        assertTrue(states().isEmpty())
        assertEquals(listOf("$OAK,Oak,2,1,Oak,13"), plain())
        server.review(made.instance, "received", """{"lists":"done"}""")
        sync()
        assertEquals(listOf("$OAK,Oak,1,1,Oak,12"), plain())
    }

    /** The item names the newest revision, and nothing here says any more that this one corrected the other. */
    @Test
    fun `a change goes also when the record was corrected and no copy of either is kept`() = amongTrees(keepDays = 0) {
        line = noNetwork
        val first = registers("Palm", "3")
        val second = registers("Palm", "4", corrects = first)
        registers("Palm", "5", corrects = second)
        val now = "$PALM,Palm 3 m,1,,Palm,3"
        assertEquals(now, plain().last())
        direct()
        server.packages.lists = { "waiting" }
        repeat(2) { sync() }
        assertEquals(3 to emptyList<String>(), server.packages.records.size to states())
        assertEquals("not before the server has dealt with it", now, plain().last())
        server.putTree(PALM, "Palm", "6", 2)
        server.review(server.packages.records.keys.last(), "received", """{"lists":"done"}""")
        sync()
        assertEquals("$PALM,Palm,2,2,Palm,6", plain().last())
    }
}
