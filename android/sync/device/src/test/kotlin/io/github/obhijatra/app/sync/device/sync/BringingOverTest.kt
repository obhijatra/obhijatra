// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.assertFails
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** An earlier store is brought over, and the app dies at any step of it. Nothing may be lost, or arrive twice. */
class BringingOverTest {
    /** One record of each kind, made before the person joined again. */
    private class Work(val sent: Made, val secret: Made, val refused: Made, val draft: Made, val waiting: Made)

    private suspend fun Field.work(): Work {
        accept("secret")
        val sent = record(files = mapOf("a.jpg" to "one".utf8()))
        val secret = record("secret")
        sync()
        server.packages.reject = { "bad_content" }
        val refused = record()
        sync()
        val draft = draft(files = mapOf("c.jpg" to "three".utf8()))
        line = noNetwork
        val waiting = record(files = mapOf("b.jpg" to "two".utf8()))
        direct()
        server.packages.reject = { null }
        return Work(sent, secret, refused, draft, waiting)
    }

    /** The person brings the store over, and the app dies at this step. False if it was done before that. */
    private suspend fun Field.diesAt(step: Int, old: String): Boolean {
        val who = person
        device.openEarlier(old, GOOD_PIN)
        var left = step
        killer = { --left == 0 }
        test.launch(start = CoroutineStart.UNDISPATCHED) {
            try {
                device.bringOver(old, who)
            } catch (_: Died) {
                // As it should be.
            }
        }
        pass(20_000)
        val hasDied = isDead
        die()
        start(who, unlock = true)
        return hasDied
    }

    private suspend fun Field.assertComplete(step: String, w: Work) {
        val arrived = listOf(w.sent, w.secret, w.waiting).map { it.instance }
        assertEquals(step, arrived.sorted(), server.packages.stored.sorted())
        val states = mapOf(
            w.sent.id to State.SENT,
            w.secret.id to State.SENT,
            w.refused.id to State.ATTENTION,
            w.draft.id to State.DRAFT,
            w.waiting.id to State.SENT
        )
        assertEquals(step, states, records().associate { it.id to it.state })
        assertEquals(step, listOf("one", "two", "three"), listOf(w.sent, w.waiting, w.draft).flatMap { textsOf(it) })
    }

    private fun atEveryStep(isLost: Boolean) = runTest(timeout = 8.minutes) {
        var step = 1
        var hasDied = true
        while (hasDied) {
            onNewPhone {
                server.addForm("form-1")
                server.addSecretForm()
                join()
                val who = account
                val old = person
                val work = work()
                if (isLost) server.restore(forms = true) else server.packages.fail = { "busy" }
                // What it had before it was set up again has to come once more, and everything only once.
                if (isLost) server.packages.stored.clear()
                sync()
                if (isLost) join() else join(who)
                hasDied = diesAt(step, old)
                server.packages.fail = { null }
                // As the screen would: whatever is left is asked for once more.
                for (left in earlier()) bringOver(left.id)
                pass(5 * MINUTES)
                assertComplete("step $step", work)

                server.order("c-1", """{"type":"resend","since":0}""", devices.last())
                engine.finalise(work.draft.id)
                engine.retry(work.refused.id)
                repeat(2) { sync() }
                assertOnlyMine("step $step")
                pass(MINUTES)
                assertEquals("step $step", 5, server.packages.records.size)
            }
            step += if (hasDied) STEPS else 0
        }
        assertTrue("$step steps", step > 60)
    }

    @Test
    fun `loses and doubles nothing at any step, when the server knows the old device`() = atEveryStep(isLost = false)

    @Test
    fun `loses and doubles nothing at any step, when the server has lost the old device`() = atEveryStep(isLost = true)

    @Test
    fun `a record that arrives while its store is brought over is known to have arrived`() = atWork {
        val who = account
        line = noNetwork
        val made = record()
        val draft = draft()
        val old = person
        direct()
        server.packages.fail = { "busy" }
        join(who)
        device.openEarlier(old, GOOD_PIN)
        val before = device.engine(old)
        before.vault.records.hold(draft.id).use {
            assertFails(Code.OPEN_ELSEWHERE) { device.bringOver(old, person) }
        }
        // The record has moved, and its package goes from the old store during the second try, which waits for a word
        // of the server at that time.
        server.packages.fail = { null }
        between(at("GET", "/pull") { next -> { request -> next(request).also { delay(8000) } } })
        coroutineScope {
            launch { before.sendNow() }
            yield()
            device.bringOver(old, person)
        }
        assertTrue(made.instance in server.packages.records)
        assertEquals(State.SENT, summary(made.id).state)
        assertEquals(State.DRAFT, summary(draft.id).state)
        assertOnlyMine()
    }

    @Test
    fun `an order to wipe the earlier store is obeyed before anything comes over`() = atWork {
        val who = account
        record()
        sync()
        draft()
        line = noNetwork
        val waiting = record()
        val old = person
        direct()
        join(who)
        server.order("c-1", """{"type":"wipe","records":"send"}""", devices.first())
        bringOver(old)
        assertEquals(emptyList<String>(), states())
        pass(5 * MINUTES)
        assertEquals(devices.first(), senderOf(waiting))
        assertEquals(emptyList<String>(), states())
        assertOnlyMine()
    }

    @Test
    fun `one that cannot be read any more does not keep the others in the earlier store`() = atWork {
        val who = account
        val made = List(3) { draft() }
        val sent = record()
        sync()
        val old = person
        val bad = made[1].id
        vault.db.write { tx -> tx.execute("UPDATE bodies SET box = zeroblob(length(box)) WHERE id = ?", bad) }
        join(who)
        repeat(2) { assertFails(Code.DAMAGED) { bringOver(old) } }
        assertEquals((made.map { it.id } + sent.id).toSet() - bad, records().map { it.id }.toSet())
        // It is offered again, so the person sees that something has stayed.
        assertEquals(1, earlier().single().drafts)
    }

    /** A record cannot go for a while, and its person joins again twice meanwhile. */
    private suspend fun Field.joinsTwice(): Made {
        val who = account
        server.packages.fail = { "busy" }
        val made = record(files = mapOf("a.jpg" to "one".utf8()))
        sync()
        repeat(2) {
            val old = person
            join(who)
            bringOver(old)
        }
        assertEquals(State.WAITING to 1, summary(made.id).state to state.unsent)
        server.packages.fail = { null }
        return made
    }

    @Test
    fun `a record is known to have arrived also after its person joined again twice`() = atWork {
        val made = joinsTwice()
        pass(5 * MINUTES)
        assertEquals(devices.first(), senderOf(made))
        assertEquals(State.SENT to 0, summary(made.id).state to state.unsent)
        assertOnlyMine()
    }

    @Test
    fun `a record is known to have arrived also if that was while it moved for the second time`() = atWork {
        val who = account
        server.packages.fail = { "busy" }
        val made = record()
        sync()
        val first = person
        join(who)
        bringOver(first)
        val second = person
        join(who)
        // The record is in the third store then, and still in the second one.
        val before = phone.databases.fault
        phone.databases.fault = { sql ->
            before(sql)
            if (sql.startsWith("DELETE FROM records")) throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE)
        }
        assertFails(Code.STORAGE_UNAVAILABLE) { bringOver(second) }
        phone.databases.fault = before
        server.packages.fail = { null }
        pass(5 * MINUTES)
        assertEquals(devices.first(), senderOf(made))
        bringOver(earlier().single().id)
        assertEquals(State.SENT to 0, summary(made.id).state to state.unsent)
        assertOnlyMine()
    }

    @Test
    fun `a record that is refused needs its person also after they joined again twice`() = atWork {
        server.packages.reject = { "bad_content" }
        val made = joinsTwice()
        pass(5 * MINUTES)
        assertEquals(State.ATTENTION to "bad_content", summary(made.id).run { state to reason })
        server.packages.reject = { null }
        engine.retry(made.id)
        pass(MINUTES)
        assertEquals(listOf("one"), received(made))
        assertOnlyMine()
    }

    @Test
    fun `what the earlier store was ordered to send again goes before it comes over`() = atWork {
        val who = account
        val made = record(files = mapOf("a.jpg" to "one".utf8()))
        sync()
        val old = person
        join(who)
        // The server is put back from a backup that has both devices, but not the record.
        server.packages.forget()
        server.startAgain { kind, _ -> kind == "submission" }
        server.order("c-1", """{"type":"resend","since":0}""", devices.first())
        pass(5 * MINUTES)
        assertEquals(emptyList<String>(), server.results)
        vault.unlock(GOOD_PIN)
        bringOver(old)
        pass(5 * MINUTES)
        assertEquals(listOf("one"), received(made))
        assertEquals(listOf("c-1 done"), server.results)
        assertEquals(State.SENT to false, summary(made.id).run { state to gone })
        assertOnlyMine()
    }

    private companion object {
        const val STEPS = 7
    }
}
