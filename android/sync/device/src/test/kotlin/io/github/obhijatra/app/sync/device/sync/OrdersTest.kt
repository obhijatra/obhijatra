// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.Tables
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Orders to lock and to send again. Wiping has its own tests. */
class OrdersTest {
    private fun withSecretForm(test: suspend Field.() -> Unit) = atWork({
        addForm("form-1")
        addForm("secret", """{"encryption":{"mode":"e2ee","recipients":["${identity.recipient}"]}}""")
    }) {
        accept("secret")
        test()
    }

    private val Field.packages get() = server.packages.manifests().map { it["package"].asText().orEmpty() }

    @Test
    fun `lock - closes the store once, and the PIN opens it again`() = atWork {
        server.order("c-1", """{"type":"lock"}""")
        sync()
        assertFalse(vault.unlocked.value)
        sync()
        assertEquals(listOf("c-1 done"), server.results)
        vault.unlock(GOOD_PIN)
        pass(MINUTES)
        assertTrue(vault.unlocked.value)
        // The same order again, because the server did not hear that it was carried out.
        server.order("c-1", """{"type":"lock"}""")
        sync()
        assertTrue(vault.unlocked.value)
        sync()
        assertEquals(listOf("c-1 done", "c-1 done"), server.results)
    }

    @Test
    fun `lock - is reported by an app that is locked already, and the PIN opens it`() = atWork {
        reopen(unlock = false)
        pass(MINUTES)
        server.order("c-1", """{"type":"lock"}""")
        sync()
        assertEquals(listOf("c-1 done"), server.results)
        vault.unlock(GOOD_PIN)
        pass(MINUTES)
        assertTrue(vault.unlocked.value)
    }

    @Test
    fun `resend - waits for the PIN when records have to be sealed again, and only then`() = atWork {
        val made = record()
        sync()
        reopen(unlock = false)
        pass(MINUTES)
        server.packages.records.clear()
        server.order("c-1", """{"type":"resend","since":0}""")
        repeat(2) { sync() }
        assertTrue(server.results.isEmpty())
        assertTrue(server.packages.records.isEmpty())
        // Another order does not wait for this one.
        server.order("c-2", """{"type":"lock"}""")
        sync()
        vault.unlock(GOOD_PIN)
        pass(MINUTES)
        assertEquals(listOf("c-2 done", "c-1 done"), server.results)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `resend - sends the same bytes of an end-to-end encrypted record, also while locked`() = withSecretForm {
        val made = record("secret", files = mapOf("a.jpg" to "photo".utf8()))
        sync()
        reopen(unlock = false)
        pass(MINUTES)
        val id = packages.single()
        server.packages.forget()
        server.order("c-1", """{"type":"resend","since":0}""")
        repeat(2) { sync() }
        assertEquals(listOf("c-1 done"), server.results)
        assertEquals(listOf(id), packages)
        val read = server.packages.openFor(id, server.identity)
        assertEquals(made.instance to "photo", read.instance to text(read.files.single().bytes))
        // Once its time here is over, the bytes go too.
        close()
        pass(31 * DAYS)
        openAgain(unlock = false)
        sync()
        assertEquals(listOf(0L, 0L, 0L), counts("records", "kept", "sealed"))
    }

    @Test
    fun `resend - sends what was finished since then again, and the server recognises it`() = atWork {
        val a = record(files = mapOf("a.jpg" to "a".utf8()))
        pass(MINUTES)
        val since = phone.now()
        pass(MINUTES)
        val b = record()
        sync()
        assertEquals(2, packages.size)
        server.order("c-1", """{"type":"resend","since":$since}""")
        repeat(2) { sync() }
        assertEquals(3, packages.size)
        assertEquals(listOf("sent", "sent"), states())
        assertEquals(listOf("c-1 done"), server.results)
        // After a server was restored from an old backup.
        server.packages.records.clear()
        server.order("c-2", """{"type":"resend","since":0}""")
        repeat(2) { sync() }
        assertEquals(setOf(a.instance, b.instance), server.packages.records.keys)
        server.order("c-3", """{"type":"resend","since":${phone.now() + 1}}""")
        repeat(2) { sync() }
        assertEquals(5, packages.size)
        assertEquals(listOf("c-1 done", "c-2 done", "c-3 done"), server.results)
    }

    @Test
    fun `resend - lets a package that is still here go again, also one the server had refused`() = withSecretForm {
        val sent = record("secret")
        sync()
        assertEquals(1, packages.size)
        server.packages.reject = { "bad_content" }
        val refused = record()
        sync()
        assertEquals(1, state.attention)
        val id = packages.last()
        // The fault in the server is mended. It makes up its mind about the package again.
        server.packages.reject = { null }
        server.packages.forget(id)
        server.order("c-1", """{"type":"resend","since":0}""")
        repeat(2) { sync() }
        assertTrue(refused.instance in server.packages.records)
        // The same package, and none for the end-to-end record: sealed again it would be another one.
        assertEquals(id, packages.last())
        assertEquals(2, packages.size)
        assertTrue(sent.instance in server.packages.records)
    }

    @Test
    fun `resend - hands in the answers again at once although the films wait for Wi-Fi`() = withSecretForm {
        fun film(seed: Int) = mapOf("film.mp4" to noise(1_200_000, seed))
        record("secret", files = film(1))
        fast()
        sync()
        assertEquals(listOf("sent"), states())
        vault.setWifiOnly(true)
        networkChanged(NetworkFacts(offline = false, metered = true, id = "mobile"))
        record(files = film(2))
        passInUse(10 * MINUTES)
        assertEquals("one film waits", 1 to 2, state.unsent to packages.size)
        server.packages.forget()
        server.order("c-1", """{"type":"resend","since":0}""")
        server.log.clear()
        passInUse(10 * MINUTES)
        assertEquals(listOf("c-1 done"), server.results)
        assertEquals("both films wait", 2 to 2, state.unsent to packages.size)
        assertTrue(outbox().all { it.lacksOnlyFiles })
        assertEquals("the answers alone", 2, asked("PATCH /packages/"))
        // The server has answered for both, so there is nothing more to ask than once an hour.
        server.log.clear()
        passInUse(30 * MINUTES)
        assertTrue("${asked("POST /packages")}", asked("POST /packages") <= 1)
    }

    /** The server is put back to what it had at this time, and asks for everything since then. */
    private suspend fun Field.goBackTo(backup: Long) {
        server.packages.forget()
        server.order("c-1", """{"type":"resend","since":$backup}""")
        repeat(2) { sync() }
        assertEquals(listOf("c-1 done"), server.results)
    }

    @Test
    fun `resend - allows for a clock that is behind the server's`() = atWork({
        ahead = 5 * DAYS
        addForm("form-1")
    }) {
        val before = record()
        sync()
        pass(MINUTES)
        val backup = server.now
        pass(MINUTES)
        val made = record()
        sync()
        goBackTo(backup)
        assertEquals(setOf(made.instance), server.packages.records.keys)
        assertEquals(1, packages.size)
        assertEquals(State.SENT, summary(before.id).state)
    }

    @Test
    fun `resend - takes what was finished while the clock was wrong, whatever the clock says now`() = atWork {
        val wrong = listOf(-20 * DAYS, 20 * DAYS).map { off ->
            phone.setClock(off)
            record().also { phone.setClock(-off) }
        }
        sync()
        assertEquals(2, server.packages.records.size)
        pass(MINUTES)
        goBackTo(server.now)
        assertEquals(wrong.map { it.instance }.toSet(), server.packages.records.keys)
    }

    @Test
    fun `resend - goes past a record for which there is no room, and sends nothing twice`() = atWork {
        val small = record()
        pass(1000)
        val large = record(files = mapOf("film.mp4" to noise(3 shl 20)))
        pass(1000)
        val last = record()
        fast()
        repeat(3) { sync() }
        assertEquals(3, server.packages.records.size)
        server.packages.reject = { "bad_content" }
        val refused = record()
        sync()
        server.packages.reject = { if (it.instance == refused.instance) "bad_content" else null }
        server.packages.forget()
        phone.space = 12L shl 20
        server.order("c-1", """{"type":"resend","since":0}""")
        server.order("c-2", """{"type":"dance"}""")
        repeat(6) { sync() }
        assertEquals(setOf(small.instance, last.instance), server.packages.records.keys)
        assertEquals(3, packages.size)
        assertEquals(State.ATTENTION, summary(refused.id).state)
        // Nor does it hold back the next order.
        assertEquals(listOf("c-2"), vault.db.read { Meta.commands.get(it) }?.map { it.id })
        // As soon as there is room the rest goes, and only then does the office hear that all is done.
        phone.space = 10L shl 30
        repeat(3) { sync() }
        assertEquals(setOf(small.instance, large.instance, last.instance), server.packages.records.keys)
        assertEquals(4, packages.size)
        assertEquals(setOf("c-2 unknown", "c-1 done"), server.results.toSet())
    }

    @Test
    fun `anything else - says that it does not know it`() = atWork {
        server.order("c-1", """{"type":"dance"}""")
        repeat(2) { sync() }
        assertEquals(listOf("c-1 unknown"), server.results)
        assertEquals(0, vault.db.read { tx -> Tables.objects.all(tx).count { it.kind == "command" } })
    }
}
