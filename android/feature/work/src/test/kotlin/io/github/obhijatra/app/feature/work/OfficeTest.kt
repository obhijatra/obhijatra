// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.sync.device.office.Office
import io.github.obhijatra.app.sync.device.vault.json
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** What the office writes, and the lists that forms use. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class OfficeTest {
    @get:Rule
    val folder = TemporaryFolder()

    private fun AtWork.write(id: String, title: String) = server.put(
        "message",
        id,
        json("""{"title":"$title","body":"Come at nine.","from":"Test Office","at":${app.phone.now()}}""")
    )

    private fun AtWork.put(row: Int, label: String = "Tree $row") = server.put(
        "entity",
        "id-$row",
        json(
            """{"list":"trees","uuid":"tree-$row","label":"$label","version":1,"owner":"",
                "data":{"height":"$row","planted":"2019"}}"""
        )
    )

    private fun AtWork.trees(rows: Int) {
        server.put(
            "list",
            "trees",
            json("""{"project":"project-1","name":"trees","title":"Trees","properties":["height"]}""")
        )
        for (row in 1..rows) put(row)
    }

    @Test
    fun `a message arrives, is counted, and is read once it is opened`() = atWork(folder) {
        val all: MessagesHolder = open(WorkPlace.Messages)
        watch(all.state)
        assertTrue(all.state.here().isEmpty())
        write("m-1", "The ferry")
        delay(1_000)
        write("m-2", "The bridge")
        engine.sendNow()
        assertEquals(2, desk.frame.state.until { it.unread == 2 }.unread)
        val two = all.state.here { it.size == 2 }
        assertEquals(listOf("The bridge" to true, "The ferry" to true), two.map { it.title to it.unread })

        val one: MessageHolder = open(WorkPlace.Message("m-1"))
        watch(one.state)
        val message = one.state.here()
        assertEquals(listOf("The ferry", "Come at nine.", "Test Office"), message.run { listOf(title, body, from) })
        assertEquals(1, desk.frame.state.until { it.unread == 1 }.unread)
        assertEquals(listOf(true, false), all.state.here { list -> list.any { !it.unread } }.map { it.unread })
        server.delete("message", "m-1")
        engine.sendNow()
        assertEquals(Loaded.Failed("not_found"), one.state.until { it is Loaded.Failed })
    }

    @Test
    fun `a message can be read when the disk is full`() = atWork(folder) {
        write("m-1", "The ferry")
        engine.sendNow()
        diskIsFull(true)
        val one: MessageHolder = open(WorkPlace.Message("m-1"))
        watch(one.state)
        assertEquals("The ferry", one.state.here().title)
    }

    @Test
    fun `a shared list is searched, and more of it is asked for`() = atWork(folder) {
        val more: MoreHolder = open(WorkPlace.Main.MORE)
        watch(more.state)
        val lists: ListsHolder = open(WorkPlace.Lists)
        watch(lists.state)
        assertTrue(lists.state.here().isEmpty())
        assertFalse(more.state.value.lists)
        trees(rows = 300)
        engine.sendNow()
        assertEquals(listOf(SharedList("trees", "Trees", 300)), lists.state.here { it.singleOrNull()?.size == 300 })
        assertTrue(more.state.until { it.lists }.lists)

        val list: ListHolder = open(WorkPlace.SharedList("trees"))
        watch(list.state)
        val first = list.state.here()
        assertEquals(Triple("Trees", 300, true), Triple(first.title, first.size, first.more))
        assertEquals(50, first.found.size)
        list.actions.more()
        assertEquals(250, list.state.here { it.found.size > 50 }.found.size)
        list.actions.more()
        assertFalse(list.state.here { it.found.size == 300 }.more)
        list.actions.search("tree 29")
        val found = list.state.here { it.found.size < 50 }
        assertEquals(11 to false, found.found.size to found.more)
        // Whoever has typed something is told how many there are of that.
        list.actions.search("tree 1")
        val many = list.state.here { it.search == "tree 1" }
        assertEquals(Triple(50, 111, true), Triple(many.found.size, many.size, many.more))
        // Another search begins with a short page again.
        list.actions.search("")
        assertEquals(50, list.state.here { it.search.isEmpty() }.found.size)

        // The office adds one that is looked for at this moment.
        list.actions.search("palm")
        list.state.here { it.found.isEmpty() }
        put(301, "Palm")
        engine.sendNow()
        assertEquals(EntryItem("tree-301", "Palm"), list.state.here { it.found.isNotEmpty() }.found.single())
    }

    @Test
    fun `an entry shows the columns of the list first, and goes when the office takes it away`() = atWork(folder) {
        trees(rows = 2)
        engine.sendNow()
        val entry: EntryHolder = open(WorkPlace.Entry("trees", "tree-2"))
        watch(entry.state)
        assertEquals(EntryPage("Tree 2", listOf("height" to "2", "planted" to "2019")), entry.state.here())
        server.delete("entity", "id-2")
        engine.sendNow()
        assertEquals(Loaded.Failed("not_found"), entry.state.until { it is Loaded.Failed })
        val list: ListHolder = open(WorkPlace.SharedList("no-such-list"))
        watch(list.state)
        assertEquals(Loaded.Failed("not_found"), list.state.until { it is Loaded.Failed })
    }
}
