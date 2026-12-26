// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncState.Activity
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.PullState
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Fetching what changed on the server. */
class PullTest {
    private suspend fun Field.pullState(): PullState = checkNotNull(vault.db.read { Meta.pull.get(it) })

    /** Without the number of the pull: one that was broken off goes on under its number. */
    private suspend fun Field.reached() = pullState().copy(number = 0, open = false)

    private suspend fun Field.messages() = vault.library.all(ItemKind.MESSAGE)

    private suspend fun Field.rowsHere() = vault.rows.list("list-1").size

    @Test
    fun `stores what the server sends and takes back`() = atWork({
        addForm("form-1")
        put("project", "project-1", json("""{"name":"Health","description":"","colour":"#336699"}"""))
        addMessage("m-1", "Hello", "Welcome")
    }) {
        val library = vault.library
        assertEquals("Health", library.one(ItemKind.PROJECT, "project-1")?.name)
        assertEquals(setOf("m-1"), library.unread())
        library.markRead("m-1")
        assertEquals(emptySet<String>(), library.unread())
        val form = library.forms().single()
        assertEquals(Triple("form-1", "form-1-v1", 0L), Triple(form.id, form.ready, form.missing))
        assertEquals("<h:html>made up</h:html>", library.xform("form-1-v1"))
        assertEquals(false to Activity.IDLE, state.locked to state.activity)
        assertEquals(0 to 0, state.unsent to state.formFilesMissing)
        assertNull(state.error)
        assertEquals(phone.now(), state.lastSync)

        server.addMessage("m-1", "Hello", "Changed")
        server.addMessage("m-2", "More", at = 2)
        server.delete("form", "form-1")
        server.put("something-new", "x", json("""{"from":"a later version"}"""))
        sync()
        assertEquals(listOf("Changed", "More"), messages().map { it.body.ifEmpty { it.title } }.sorted())
        assertEquals(setOf("m-2"), library.unread())
        assertEquals(emptyList<Any>(), library.forms())
        // Nothing uses the form's file any more.
        assertEquals(0L, vault.db.read { Tables.files.count(it) })
    }

    @Test
    fun `goes on after a connection that broke between two pages`() = atWork {
        server.addList()
        for (n in 0 until 1000) server.addRow(n)
        between(at("GET", "/pull", first(2)))
        sync()
        assertEquals(Code.NO_CONNECTION, state.error)
        assertTrue("${rowsHere()}", rowsHere() in 201..999)
        direct()
        sync()
        assertEquals(1000, rowsHere())
        assertNull(state.error)
    }

    @Test
    fun `applies nothing from a page that this server did not make for this request`() = atWork {
        val before = reached()
        server.addMessage("m-1", "Hello")
        val stranger = TestKey.make()
        var earlier: Reply? = null
        val faults: Map<String, (Reply) -> Reply> = mapOf(
            "changed body" to { p -> Reply(p.status, text(p.body).replace("Hello", "Hallo").utf8(), p.headers) },
            "no proof" to { p -> Reply(p.status, p.body) },
            "signed by a stranger" to { p ->
                val proof = sign(Kind.PAGE, json("""{"sha256":"${sha256(p.body)}"}"""), stranger)
                Reply(p.status, p.body, mapOf("Obhijatra-Page" to proof))
            },
            "made for an earlier request" to { p ->
                val old = earlier
                earlier = p
                old ?: Reply(p.status, p.body)
            }
        )
        for ((name, fault) in faults) {
            between(at("GET", "/pull") { next -> { r -> fault(next(r)) } })
            sync()
            if (name.startsWith("made")) sync()
            assertEquals(name, Code.BAD_PAGE, state.error)
            assertEquals(name, before, reached())
            assertEquals(name, emptyList<Any>(), messages())
            direct()
        }
        sync()
        assertEquals(1, messages().size)
    }

    @Test
    fun `refuses a page with an item that makes no sense, although it is signed`() = atWork {
        val before = reached()
        val device = server.devices.values.single().id
        val items = mapOf(
            "an item without data" to """{"kind":"form","id":"x","op":"put"}""",
            "a form without its file" to """{"kind":"form","id":"x","op":"put","data":{"name":"x"}}""",
            "a row without a list" to
                """{"kind":"entity","id":"x","op":"put","data":{"uuid":"x","label":"x","version":1,"data":{}}}""",
            "a row without its ID in forms" to
                """{"kind":"entity","id":"x","op":"put","data":{"list":"x","label":"x","version":1,"data":{}}}""",
            "an unknown operation" to """{"kind":"message","id":"x","op":"maybe","data":{}}""",
            "an item that is no object" to "5"
        )
        for ((name, item) in items) {
            between(
                at("GET", "/pull") { _ ->
                    { r ->
                        val token = r.headers["Obhijatra-Request"].orEmpty().split('.')[1]
                        val j = parseStrictObject(checkNotNull(fromBase64url(token)))["j"].asText()
                        val page = json(
                            """{"v":1,"site":"${server.id}","device":"$device","reset":false,"more":false,
                                "cursor":"x","time":1,"items":[$item]}"""
                        )
                        val hash = sha256(page.toString())
                        val proof = json("""{"sha256":"$hash","j":"$j","device":"$device","iat":1}""")
                        reply(page, mapOf("Obhijatra-Page" to sign(Kind.PAGE, proof, server.key)))
                    }
                }
            )
            sync()
            assertEquals(name, Code.BAD_PAGE, state.error)
            assertEquals(name, before, reached())
            direct()
        }
    }

    @Test
    fun `keeps the old state until a restart has ended, and records for ever`() = atWork({
        addForm("form-1", LIST_FORM)
        addList()
        for (n in 0 until 300) addRow(n)
        addForm("form-2", xform = "another form")
        addMessage("m-1", "Hello")
    }) {
        draft()
        record()
        sync()
        draft("form-2")
        line = noNetwork
        record("form-2")
        direct()
        assertEquals(listOf("draft", "draft", "sent", "waiting"), states().sorted())

        server.startAgain { _, id -> id in setOf("form-2", "m-1", "row-7") }
        server.addRow(8, """{"label":"New name","version":2,"data":{}}""")
        between(at("GET", "/pull", first(1)))
        sync()
        // Half-way: everything old is still there.
        assertEquals(2, vault.library.forms().size)
        assertTrue(vault.rows.list("list-1").has(uuidOf(7)))
        direct()
        sync()
        assertEquals(listOf("form-1"), vault.library.forms().map { it.id })
        assertEquals(emptyList<Any>(), messages())
        val list = vault.rows.list("list-1")
        assertEquals(299 to false, list.size to list.has(uuidOf(7)))
        assertEquals("New name", list.get(uuidOf(8))?.label)
        // The record that had not been sent has gone out; drafts and copies are as they were.
        assertEquals(listOf("draft", "draft", "sent", "sent"), states().sorted())
        // A draft of a form that is gone can still be opened with its own version.
        assertEquals("another form", vault.library.xform("form-2-v1"))
    }

    @Test
    fun `begins a restart again when the server does, or when the app was closed in the middle`() = atWork({
        addForm("form-1", LIST_FORM)
        addList()
        for (n in 0 until 300) addRow(n)
    }) {
        suspend fun assertAt(generation: Long, resetting: Boolean, rows: Int) = assertEquals(
            Triple(generation, resetting, rows),
            pullState().run { Triple(this.generation, this.resetting, rowsHere()) }
        )
        val began = pullState().generation
        server.startAgain { _, id -> id == "row-7" }
        between(at("GET", "/pull", first(2)))
        sync()
        assertAt(began + 1, resetting = true, rows = 300)
        // The rights change once more before the first complete state has ended.
        direct()
        server.startAgain { _, id -> id == "row-1" || id == "row-299" }
        between(at("GET", "/pull", first(1)))
        sync()
        assertAt(began + 2, resetting = true, rows = 300)
        reopen(unlock = true)
        assertEquals(300, rowsHere())
        direct()
        sync()
        assertAt(began + 2, resetting = false, rows = 297)
        assertTrue(pullState().whole)
        val list = vault.rows.list("list-1")
        assertEquals(listOf(false, false, false), listOf(7, 1, 299).map { list.has(uuidOf(it)) })
    }

    @Test
    fun `fills a list attachment from the rows on the phone`() = atWork({
        addForm("form-1", LIST_FORM)
        addList()
        addRow(1, """{"label":"রহিমা","data":{"age":41,"village":"North, east"}}""")
        addRow(2)
        addRow(3, list = "list-2")
    }) {
        suspend fun csv(name: String) =
            vault.library.attachment("form-1-v1", name)?.use { it.readBytes().decodeToString() }
        val whole = csv("People.CSV").orEmpty()
        val branch = checkNotNull(Regex(",1,1,([0-9a-f-]{36}),").find(whole)).groupValues[1]
        val head = "name,label,__version,__trunkVersion,__branchId,age,village\r\n"
        val second = "${uuidOf(2)},Person 2,1,1,$branch,30,Test\r\n"
        assertEquals("$head$second${uuidOf(1)},রহিমা,1,1,$branch,41,\"North, east\"\r\n", whole)
        assertNull(csv("unknown.csv"))
        server.delete("entity", "row-1")
        sync()
        assertEquals("$head$second", csv("people.csv"))
        // A list the person may not see any more: a draft can still be finished, but finds nobody.
        server.delete("list", "list-1")
        sync()
        assertEquals("name,label,__version,__trunkVersion,__branchId\r\n", csv("people.csv"))
    }

    @Test
    fun `does not offer a form with a list before the whole list has arrived`() = withNewPhone {
        server.addForm("form-1", LIST_FORM)
        server.addList()
        for (n in 0 until 500) server.addRow(n)
        between(at("GET", "/pull", first(2)))
        join()
        assertEquals(listOf("form-1" to null), vault.library.forms().map { it.id to it.ready })
        direct()
        sync()
        assertEquals("form-1-v1", vault.library.form("form-1")?.ready)
    }

    @Test
    fun `survives an expired nonce, a server that forgot all nonces, and a request sent twice`() = atWork {
        server.addMessage("m-1", "1")
        server.forgetNonces()
        sync()
        assertNull(state.error)
        server.addMessage("m-2", "2")
        pass(12 * MINUTES)
        sync()
        assertNull(state.error)
        server.addMessage("m-3", "3")
        // The network repeats a request; the server answers the copy with a refusal that nobody hears.
        between { next -> { r -> listOf(next(r), next(r)).first() } }
        sync()
        assertNull(state.error)
        assertEquals(3, messages().size)
        // Only one retry: a server that refuses every nonce does not keep the phone busy.
        var asked = 0
        between(
            at(
                "GET",
                "/pull",
                always {
                    asked++
                    answer(401, """{"code":"nonce_expired"}""", mapOf("Obhijatra-Nonce" to "x"))
                }
            )
        )
        sync()
        assertEquals(2 to Code.NONCE_EXPIRED, asked to state.error)
    }

    @Test
    fun `loses nothing when the answer to a page is lost`() = atWork {
        server.addMessage(uuid(), "1")
        between(at("GET", "/pull", times(1, loseAnswer)))
        sync()
        sync()
        assertEquals(1, messages().size)
    }
}
