// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.assertFails
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A server that has lost the account as well. The office makes the account again, and the person joins with a new
 * code; only they can say whose the earlier store is.
 */
class LostAccountTest {
    private class Lost(val old: String, val sent: Made, val draft: Made, val waiting: Made, val finishedAt: Long)

    private fun afterLoss(test: suspend Field.(Lost) -> Unit) = atWork {
        val sent = record(files = mapOf("a.jpg" to "one".utf8()))
        sync()
        val draft = draft()
        line = noNetwork
        val waiting = record(files = mapOf("b.jpg" to "two".utf8()))
        val lost = Lost(person, sent, draft, waiting, phone.now())
        direct()
        server.restore(forms = true)
        sync()
        join()
        test(lost)
    }

    @Test
    fun `asks whose the earlier store is, and moves nothing without a yes`() = afterLoss { lost ->
        pass(MINUTES)
        assertTrue(server.packages.records.isEmpty())
        val offered = earlier().single()
        assertEquals(lost.old to "Test Collector", offered.id to offered.name)
        assertEquals(listOf(false, true, false), offered.run { listOf(sameAccount, canOpen, agreed) })
        assertEquals(1 to 1, offered.waiting to offered.drafts)
        assertEquals(lost.finishedAt to lost.finishedAt, offered.finishedFrom to offered.finishedTo)
        device.openEarlier(lost.old, GOOD_PIN)
        device.notSame(lost.old, person)
        assertTrue(earlier().isEmpty())
        assertFails(Code.NOT_FOUND) { device.bringOver(lost.old, person) }
        assertFalse(device.engine(lost.old).vault.unlocked.value)
        reopen(unlock = true)
        pass(MINUTES)
        assertTrue(earlier().isEmpty())
        assertTrue(server.packages.records.isEmpty())
        // Whoever joins next is asked again.
        join()
        assertEquals(lost.old, earlier().single().id)
    }

    @Test
    fun `takes everything over after a yes with the old PIN`() = afterLoss { lost ->
        bringOver(lost.old)
        pass(MINUTES)
        assertEquals(devices.single(), senderOf(lost.waiting))
        assertEquals(State.SENT, summary(lost.waiting.id).state)
        // The server may have lost it, so it goes once more.
        assertEquals(State.SENT to false, summary(lost.sent.id).run { state to gone })
        assertEquals(listOf("one"), received(lost.sent))
        engine.finalise(lost.draft.id)
        pass(MINUTES)
        assertTrue(lost.draft.instance in server.packages.records)
        assertOnlyMine()
    }

    @Test
    fun `takes only finished records over when the PIN is forgotten, and the rest when it is found`() =
        afterLoss { lost ->
            device.bringOver(lost.old, person, withoutPin = true)
            pass(MINUTES)
            assertEquals(listOf("two"), received(lost.waiting))
            assertEquals(0 to 0, state.unsent to state.drafts)
            val left = earlier().single()
            assertEquals(lost.old to true, left.id to left.agreed)
            assertEquals(0 to 1, left.waiting to left.drafts)
            reopen(unlock = true)
            bringOver(lost.old)
            // The server has this one from the new device, and does not get it again.
            assertEquals(State.SENT, summary(lost.waiting.id).state)
            assertEquals(State.DRAFT, summary(lost.draft.id).state)
            assertTrue(earlier().isEmpty())
            assertOnlyMine()
        }

    @Test
    fun `takes over what a wiped store still holds`() = atWork {
        line = noNetwork
        val made = record()
        direct()
        server.packages.fail = { "busy" }
        server.order("c-1", """{"type":"wipe"}""")
        sync()
        val old = person
        server.packages.fail = { null }
        server.restore(forms = true)
        sync()
        join()
        val offered = earlier().single()
        assertEquals(listOf(old, "", false), offered.run { listOf(id, name, canOpen) })
        assertEquals(1 to 0, offered.waiting to offered.drafts)
        device.bringOver(old, person, withoutPin = true)
        pass(MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertOnlyMine()
    }

    @Test
    fun `keeps the answer about the keys of a form, which the person gave under the old account`() = atWork({
        addSecretForm()
    }) {
        accept("secret")
        val draft = draft("secret")
        val old = person
        server.restore(forms = true)
        sync()
        join()
        assertEquals(KeyQuestion.FIRST, vault.library.form("secret")?.question)
        bringOver(old)
        assertEquals(KeyQuestion.NOTHING, vault.library.form("secret")?.question)
        val brought = records().single()
        assertEquals(State.DRAFT to draft.instance, brought.state to brought.instance)
        engine.finalise(brought.id)
    }

    @Test
    fun `is not a reason to offer the store of a neighbour whose phone the server knows`() = atWork {
        draft()
        val neighbour = person
        join()
        assertTrue(earlier().isEmpty())
        assertFails(Code.NOT_FOUND) { device.bringOver(neighbour, person, withoutPin = true) }
    }

    @Test
    fun `leaves a draft that is open on another screen, and brings it later`() = afterLoss { lost ->
        val other = device.engine(lost.old)
        other.vault.unlock(GOOD_PIN)
        val held = other.vault.records.hold(lost.draft.id)
        assertFails(Code.OPEN_ELSEWHERE) { device.bringOver(lost.old, person) }
        val left = earlier().single()
        assertEquals(true to 1, left.agreed to left.drafts)
        pass(MINUTES)
        assertEquals(State.SENT, summary(lost.waiting.id).state)
        held.close()
        device.bringOver(lost.old, person)
        assertEquals(State.DRAFT, summary(lost.draft.id).state)
        assertOnlyMine()
    }
}
