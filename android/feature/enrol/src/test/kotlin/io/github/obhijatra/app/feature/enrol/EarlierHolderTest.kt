// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.enrol.Shell.Companion.NEW_PIN
import io.github.obhijatra.app.feature.enrol.Shell.Companion.OTHER_PIN
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.madeUp
import io.github.obhijatra.app.sync.device.vault.newDraft
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** What somebody left on this phone before joining again: brought over with the old PIN, without it, or not at all. */
class EarlierHolderTest {
    private val Shell.earlier get() = at<EarlierHolder>()
    private val Shell.shown get() = earlier.state.value
    private val Shell.working: SyncEngine get() = checkNotNull(now.working)
    private val saidDone = "said ${R.string.collect_earlier_done}"

    private suspend fun Shell.records() =
        working.vault.records.list(*RecordSummary.State.entries.toTypedArray()).map { it.title }.sorted()

    /**
     * Somebody has two drafts and a finished record that the server does not have, and joins again.
     *
     * @param sameAccount if not, the server was set up again and knows nobody any more.
     */
    private fun joinedAgain(sameAccount: Boolean = true, test: suspend Shell.() -> Unit) = onANewPhone {
        server.addForm("form-1")
        joins(below.link("Asim Pahar"))
        below.line = noNetwork
        with(working) {
            vault.newDraft(version = "form-1-v1", title = "First draft")
            val second = vault.newDraft(version = "form-1-v1", title = "Second draft")
            vault.addFile(second, "photo.jpg", madeUp(300_000))
            finalise(vault.newDraft(version = "form-1-v1", title = "Finished"))
        }
        val account = server.devices.values.single().account
        if (!sameAccount) {
            server.restore(forms = true)
            below.direct()
            working.sendNow()
            pass(10_000)
        }
        openAgain()
        below.direct()
        at<UnlockHolder>().join()
        go(EnrolDestination.Scan)
        at<ScanHolder>().read(if (sameAccount) below.link("Asim Pahar", account) else below.link("Asim Pahar"))
        at<JoinCheckHolder>().join()
        // Nothing leaves the phone while the person decides, so that a test knows what is still there.
        server.packages.fail = { "busy" }
        choosesPin(OTHER_PIN)
        test()
    }

    private fun Shell.brings(pin: String) {
        shown.pin.setTextAndPlaceCursorAtEnd(pin)
        earlier.bring()
    }

    // ---- With the old PIN ----

    @Test
    fun `everything comes over with the old PIN`() = joinedAgain {
        val left = checkNotNull(shown.left)
        assertEquals(EarlierStage.PIN, shown.stage)
        assertEquals("Asim Pahar", left.name)
        assertEquals(Triple(1, 2, true), Triple(left.waiting, left.drafts, left.canOpen))
        assertTrue(left.finishedFrom > 0 && left.finishedFrom == left.finishedTo)
        assertEquals(emptyList<String>(), records())

        val earlier = earlier
        brings(NEW_PIN)
        earlier.bring()
        earlier.later()
        earlier.forgotten()
        quiet()
        assertEquals(listOf(saidDone), told.filter { it.startsWith("said") })
        assertEquals(listOf("Finished", "First draft", "Second draft"), records())
        // The server has not yet said which forms there are.
        at<FirstFormsHolder>()
        server.packages.fail = { null }
        pass(10 * 60_000)
        assertEquals(1, server.packages.records.size)
        go(EnrolDestination.Earlier)
        assertEquals(null to true, shown.left to shown.looked)
    }

    @Test
    fun `it says how far it has come`() = joinedAgain {
        val seen = mutableListOf<Moved?>()
        place.launch { earlier.state.collect { seen += it.moved } }
        brings(NEW_PIN)
        quiet()
        val moved = seen.filterNotNull()
        assertTrue("$moved", moved.isNotEmpty())
        assertEquals(moved.sortedBy { it.part }, moved)
        assertTrue(moved.all { it.part <= it.whole } && moved.last().whole == 3)
        assertNull(seen.last())
    }

    @Test
    fun `a wrong PIN says so, and after too many of them it goes without`() = joinedAgain {
        brings("")
        quiet()
        assertNull(shown.wrongPin)
        brings("999888")
        quiet()
        assertEquals("wrong_pin", shown.wrongPin)
        assertFalse(shown.busy)
        repeat(3) {
            brings("999888")
            quiet()
        }
        brings(NEW_PIN)
        quiet()
        assertEquals("pin_wait", shown.wrongPin)
        assertEquals(EarlierStage.PIN, shown.stage)
        var tries = 0
        while (shown.stage == EarlierStage.PIN) {
            // Counted here too: with the last one the drafts are lost for good.
            assertEquals(6 - tries, shown.left?.triesLeft)
            check(tries++ < 10)
            pass(3_600_000)
            // So long a pause may have locked the new store as well.
            if (screen == EnrolDestination.Unlock) unlocks(OTHER_PIN)
            brings("999888")
            quiet()
        }
        // The drafts are lost, and the finished record goes by itself. Whoever comes back later reads the same.
        assertEquals("pin_locked" to EarlierStage.WITHOUT_PIN, shown.wrongPin to shown.stage)
        assertEquals(Triple(1, 2, false), shown.left?.run { Triple(waiting, drafts, canOpen) })
        go(EnrolDestination.Earlier)
        assertTrue(shown.isLocked)
        assertEquals(2, shown.left?.drafts)
        earlier.bringFinished()
        quiet()
        assertNull(screen)
    }

    // ---- Without it ----

    @Test
    fun `without the PIN the finished records go, and the rest waits in case it is found`() = joinedAgain {
        earlier.forgotten()
        assertEquals(EarlierStage.WITHOUT_PIN, shown.stage)
        earlier.remembered()
        assertEquals(EarlierStage.PIN, shown.stage)
        earlier.forgotten()
        earlier.bringFinished()
        // Nobody is told that everything has come over.
        at<FirstFormsHolder>()
        assertFalse(saidDone in told)
        server.packages.fail = { null }
        pass(10 * 60_000)
        assertEquals(1, server.packages.records.size)
        assertEquals(emptyList<String>(), records())

        // From the page "More", weeks later.
        at<FirstFormsHolder>().goToForms()
        go(EnrolDestination.Earlier)
        assertEquals(EarlierStage.PIN to 2, shown.stage to shown.left?.drafts)
        brings(NEW_PIN)
        quiet()
        assertNull(screen)
        assertTrue(saidDone in told)
        assertEquals(listOf("First draft", "Second draft"), records().filter { "draft" in it })
    }

    @Test
    fun `later leads on, and nothing is lost`() = joinedAgain {
        earlier.later()
        at<FirstFormsHolder>().goToForms()
        assertNull(screen)
        pass(10_000)
        go(EnrolDestination.Earlier)
        assertEquals(2, shown.left?.drafts)
        earlier.later()
        quiet()
        assertNull(screen)
    }

    // ---- Whose it is ----

    @Test
    fun `after the server was set up again only the person can say whose it is`() = joinedAgain(sameAccount = false) {
        assertEquals(EarlierStage.WHO, shown.stage)
        earlier.itIsMe()
        assertEquals(EarlierStage.PIN, shown.stage)
        brings(NEW_PIN)
        quiet()
        assertEquals(listOf("Finished", "First draft", "Second draft"), records())
    }

    @Test
    fun `what belongs to somebody else is not offered again`() = joinedAgain(sameAccount = false) {
        earlier.itIsSomebodyElse()
        at<FirstFormsHolder>()
        assertFalse(saidDone in told)
        go(EnrolDestination.Earlier)
        assertEquals(null to true, shown.left to shown.looked)
        assertEquals(emptyList<String>(), records())
        // Their store is still on this phone, for them.
        assertEquals(2, now.people.size)
    }

    @Test
    fun `several old stores are asked for one after the other, the newest first`() = joinedAgain {
        earlier.later()
        pass(10_000)
        working.vault.newDraft(version = "form-1-v1", title = "Third draft")
        go(EnrolDestination.Join)
        joins(below.link("Asim Pahar", server.devices.values.first().account), "602917")
        go(EnrolDestination.Earlier)
        assertEquals(1, shown.left?.drafts)
        // Each has the PIN of its time. What was typed for one does not stand there for the next.
        brings(OTHER_PIN)
        quiet()
        assertEquals("" to 2, shown.pin.text.toString() to shown.left?.drafts)
        assertEquals(null to null, shown.wrongPin to shown.problem)
        brings(NEW_PIN)
        quiet()
        assertNull(screen)
        assertEquals(listOf("Finished", "First draft", "Second draft", "Third draft"), records())
    }

    // ---- Broken off ----

    /** Does something when the second record is about to be written into the new store. */
    private fun Shell.inTheMiddle(what: () -> Unit) {
        var records = 0
        below.phone.databases.fault = { sql -> if ("INTO records" in sql && ++records == 2) what() }
    }

    @Test
    fun `a store that locks in the middle goes on where it was`() = joinedAgain {
        val engine = working
        inTheMiddle { engine.vault.lockNow() }
        brings(NEW_PIN)
        quiet()
        at<UnlockHolder>()
        unlocks(OTHER_PIN)
        assertEquals(EarlierStage.PIN to null, shown.stage to shown.problem)
        assertTrue("some, but not all of it", records().size in 1..2)
        brings(NEW_PIN)
        quiet()
        assertEquals(listOf("Finished", "First draft", "Second draft"), records())
        assertEquals(1, told.count { it == saidDone })
    }

    @Test
    fun `also when the app is closed in the middle`() = joinedAgain {
        inTheMiddle { throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE) }
        brings(NEW_PIN)
        quiet()
        assertEquals("storage_unavailable", shown.problem)
        assertFalse(shown.busy)
        openAgain()
        // Who joined again is one person, however many stores there are.
        assertEquals(1, now.people.size)
        unlocks(OTHER_PIN)
        assertNull(screen)
        go(EnrolDestination.Earlier)
        assertEquals(EarlierStage.PIN, shown.stage)
        pass(10_000)
        brings(NEW_PIN)
        quiet()
        assertEquals(listOf("Finished", "First draft", "Second draft"), records())
    }

    @Test
    fun `a full phone says so, and nothing is lost`() = joinedAgain {
        diskIsFull(true)
        brings(NEW_PIN)
        quiet()
        assertEquals("storage_full" to null, shown.problem to shown.wrongPin)
        assertNotNull(shown.left)
        diskIsFull(false)
        brings(NEW_PIN)
        quiet()
        assertEquals(listOf("Finished", "First draft", "Second draft"), records())
    }

    @Test
    fun `what cannot be read is not taken for nothing`() = joinedAgain {
        below.phone.databases.fault = { throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE) }
        go(EnrolDestination.FirstForms)
        go(EnrolDestination.Earlier)
        assertEquals(Triple(false, null, "storage_unavailable"), Triple(shown.looked, shown.left, shown.problem))
        // Whoever goes on finds it under "More".
        earlier.later()
        quiet()
        assertNull(screen)
    }
}
