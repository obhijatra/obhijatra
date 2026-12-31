// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.assertFails
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The server was set up again from a backup in which it did not know this phone. */
class RestoredServerTest {
    private fun withSecretForm(test: suspend Field.() -> Unit) = atWork({
        addForm("form-1")
        addSecretForm()
    }) {
        accept("secret")
        test()
    }

    @Test
    fun `hands its records over by itself once the same person has joined again`() = atWork {
        val (first) = devices
        val who = account
        line = noNetwork
        val old = listOf(record(files = mapOf("a.jpg" to "photo".utf8())), record())
        val before = engine
        direct()
        server.restore(forms = true)
        sync()
        assertEquals(Code.UNKNOWN_DEVICE to "unknown_device", state.error to state.refused)
        assertEquals(2, state.unsent)
        join(who)
        pass(5 * MINUTES)
        sync()
        for (made in old) assertNotEquals(first, checkNotNull(senderOf(made)))
        assertEquals(listOf("photo"), received(old.first()))
        assertEquals(2, server.packages.stored.size)
        assertEquals(0 to 0, before.state.value.unsent to state.unsent)
    }

    @Test
    fun `hands over the others when the disk cannot read one of them, and that one when it can`() = atWork {
        val who = account
        line = noNetwork
        val first = record()
        val second = record()
        direct()
        server.restore(forms = true)
        sync()
        val before = phone.databases.fault
        var isBroken = true
        phone.databases.fault = { sql ->
            before(sql)
            // The pieces of the first record, which are the first that are asked for.
            if (isBroken && "FROM sealed" in sql && "ORDER BY" in sql) {
                isBroken = false
                throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE)
            }
        }
        join(who)
        pass(5 * MINUTES)
        assertEquals(listOf(second.instance, first.instance), server.packages.manifests().map { it.instance })
    }

    @Test
    fun `does not hand anything over by itself to another person, nor to another server`() = atWork {
        val who = account
        line = noNetwork
        record()
        val before = engine
        direct()
        server.restore(forms = true)
        join()
        pass(5 * MINUTES)
        // The same person has joined another office with this phone, where they have the same ID.
        val other = MadeUpServer(phone::now, "https://other.example.org")
        between { next -> { r -> if (r.url.startsWith(other.url)) other.handle(r) else next(r) } }
        val enrolment = device.enrol(readLink(other.link(other.newCode(who))))
        device.createVault(enrolment.id, GOOD_PIN)
        pass(5 * MINUTES)
        assertEquals(1, before.state.value.unsent)
        assertEquals(0 to 0, server.packages.records.size to other.packages.records.size)
    }

    @Test
    fun `hands over each record once although the app dies at any step`() = runTest(timeout = 3.minutes) {
        var step = 1
        var isWhole = false
        while (!isWhole) {
            onNewPhone {
                server.addForm("form-1")
                join()
                val code = server.newCode(account)
                line = noNetwork
                val old = listOf(record(files = mapOf("a.jpg" to "photo".utf8())), record())
                direct()
                server.restore(forms = true)
                sync()
                val enrolment = device.enrol(readLink(server.link(code)))
                var left = step
                killer = { --left == 0 }
                test.launch(start = CoroutineStart.UNDISPATCHED) {
                    try {
                        device.createVault(enrolment.id, GOOD_PIN)
                    } catch (_: Died) {
                        // As it should be.
                    }
                }
                pass(20_000)
                isWhole = !isDead
                die()
                device.start()
                device.unfinished().firstOrNull()?.let { device.createVault(it.id, GOOD_PIN) }
                pass(5 * MINUTES)
                assertEquals("step $step", old.map { it.instance }.sorted(), server.packages.stored.sorted())
            }
            step += if (isWhole) 0 else 3
        }
        assertTrue("$step steps", step > 20)
    }

    @Test
    fun `brings sent records along, which may be lost, and sends them once more`() = atWork {
        val who = account
        val sent = record(files = mapOf("a.jpg" to "one".utf8()))
        sync()
        line = noNetwork
        val waiting = record()
        val later = record()
        val old = person
        direct()
        server.restore(forms = true)
        sync()
        server.packages.reject = { m -> if (m.instance == later.instance) "cannot_open" else null }
        join(who)
        pass(MINUTES)
        assertTrue(waiting.instance in server.packages.records)
        val offered = earlier().single()
        assertEquals(true to true, offered.sameAccount to offered.canOpen)
        assertEquals(0 to 0, offered.waiting to offered.drafts)
        bringOver(old)
        pass(5 * MINUTES)
        assertEquals(listOf("one"), received(sent))
        assertEquals(
            listOf(State.SENT, false, true),
            summary(sent.id).run { listOf(state, gone, mayCorrect) }
        )
        assertEquals(
            listOf(State.SENT, false, "received"),
            summary(waiting.id).run { listOf(state, gone, review) }
        )
        assertEquals(State.ATTENTION to "cannot_open", summary(later.id).run { state to reason })
        assertEquals(1 to 1, state.unsent to state.attention)
        // The office asks for everything that this phone still has.
        server.packages.reject = { null }
        server.order("c-1", """{"type":"resend","since":0}""")
        repeat(2) { sync() }
        // For the same package the server has only its old answer.
        assertEquals(State.ATTENTION, summary(later.id).state)
        engine.retry(later.id)
        pass(MINUTES)
        assertEquals(3, server.packages.records.size)
        assertOnlyMine()
    }

    @Test
    fun `sends the sealed bytes it has under its new ID, also of records that only a key holder reads`() =
        withSecretForm {
            val who = account
            val sent = record("secret", files = mapOf("a.jpg" to "one".utf8()))
            sync()
            line = noNetwork
            val waiting = record("secret")
            val old = person
            val before = server.packages.manifests().single()["content"]
            direct()
            server.restore(forms = true)
            sync()
            join(who)
            bringOver(old)
            pass(MINUTES)
            // The keys were accepted for this account, not for one store of it.
            assertEquals(KeyQuestion.NOTHING, vault.library.form("secret")?.question)
            assertEquals(setOf(waiting.instance, sent.instance), server.packages.records.keys)
            val again = server.packages.manifests().single { it.instance == sent.instance }
            assertEquals(before, again["content"])
            assertEquals(listOf("sent", "sent"), states())
        }

    @Test
    fun `sends once more what comes over after the order to do so was carried out, in the order it was made`() =
        atWork {
            val who = account
            val first = record(files = mapOf("a.jpg" to "one".utf8()))
            sync()
            val second = record(corrects = first.id)
            sync()
            val old = person
            server.restore(forms = true)
            sync()
            server.order("c-1", """{"type":"resend","since":0}""")
            join(who)
            repeat(2) { sync() }
            assertEquals(listOf("c-1 done"), server.results)
            assertEquals(0, server.packages.records.size)
            bringOver(old)
            pass(5 * MINUTES)
            assertEquals(listOf(first, second).map { it.instance }, server.packages.manifests().map { it.instance })
            assertEquals(listOf("one"), received(second))
            assertEquals(listOf(false, false), records().map { it.gone })
            assertOnlyMine()
        }

    @Test
    fun `asks the server whether it knows the old device, if that has not heard it yet`() = atWork {
        val who = account
        val sent = record()
        sync()
        val old = person
        server.restore(forms = true)
        join(who)
        bringOver(old)
        pass(5 * MINUTES)
        assertTrue(sent.instance in server.packages.records)
        assertOnlyMine()
    }

    @Test
    fun `does not bring back a record that the server did not have any more before that`() = atWork {
        val who = account
        val deleted = record()
        sync()
        server.startAgain { kind, _ -> kind == "submission" }
        sync()
        assertTrue(summary(deleted.id).gone)
        val old = person
        server.restore(forms = true)
        sync()
        join(who)
        bringOver(old)
        pass(5 * MINUTES)
        assertEquals(0, server.packages.records.size)
        assertEquals(State.SENT to true, summary(deleted.id).run { state to gone })
    }

    @Test
    fun `sends the others once more when there is no room to seal one of them again`() = atWork {
        val who = account
        val large = record(files = mapOf("film.mp4" to noise(3 shl 20)))
        pass(1000)
        val small = record()
        fast()
        repeat(3) { sync() }
        val old = person
        server.restore(forms = true)
        sync()
        join(who)
        phone.space = 12L shl 20
        assertFails(Code.STORAGE_FULL) { bringOver(old) }
        pass(5 * MINUTES)
        assertEquals(setOf(small.instance), server.packages.records.keys)
        phone.space = 10L shl 30
        bringOver(earlier().single().id)
        fast()
        repeat(3) { sync() }
        assertEquals(setOf(small.instance, large.instance), server.packages.records.keys)
        assertOnlyMine()
    }

    @Test
    fun `goes on with a draft of an earlier version of the form`() = atWork {
        val who = account
        val draft = draft()
        val second = """{"version_id":"form-1-v2","version":"2"}"""
        server.addForm("form-1", second, "<h:html>the second</h:html>")
        sync()
        val old = person
        server.restore(forms = true)
        sync()
        join(who)
        bringOver(old)
        sync()
        assertEquals("<h:html>made up</h:html>", vault.library.xform("form-1-v1"))
        assertEquals("form-1-v2", vault.library.form("form-1")?.ready)
        engine.finalise(draft.id)
        pass(MINUTES)
        assertTrue(draft.instance in server.packages.records)
    }

    @Test
    fun `lets the old store be opened when only its new ID has had news for a month`() = atWork {
        val who = account
        val draft = draft()
        server.restore(forms = true)
        sync()
        val old = person
        close()
        pass(40 * DAYS)
        openAgain(unlock = false)
        assertFails(Code.OFFLINE_TOO_LONG) { device.openEarlier(old, GOOD_PIN) }
        join(who)
        bringOver(old)
        assertEquals(State.DRAFT, summary(draft.id).state)
    }
}
