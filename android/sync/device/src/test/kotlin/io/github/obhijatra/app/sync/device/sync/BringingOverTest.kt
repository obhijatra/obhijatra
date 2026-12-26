// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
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

    private companion object {
        const val STEPS = 7
    }
}
