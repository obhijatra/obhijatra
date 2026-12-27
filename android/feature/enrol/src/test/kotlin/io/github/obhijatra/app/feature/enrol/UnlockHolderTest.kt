// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.feature.enrol.Shell.Companion.NEW_PIN
import io.github.obhijatra.app.feature.enrol.Shell.Companion.OTHER_PIN
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.vault.newDraft
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The lock: the right PIN, wrong ones, waiting, several people, and an office that empties the phone meanwhile. */
class UnlockHolderTest {
    private val Shell.lock get() = at<UnlockHolder>()
    private val Shell.shown get() = lock.state.value

    /** A phone on which one person has joined, and which has just been switched on again. */
    private fun locked(test: suspend Shell.() -> Unit) = onANewPhone {
        joins(below.link("Asim Pahar"))
        openAgain()
        at<UnlockHolder>()
        test()
    }

    // ---- The right PIN ----

    @Test
    fun `the right PIN opens the work of the person who asks`() = locked {
        val first = shown
        assertEquals("Asim Pahar" to 1, first.person.name to first.people.size)
        assertEquals("Test Organisation", first.person.site)
        enter("48291", lock::digit)
        lock.digit(9)
        lock.erase()
        lock.digit(5)
        assertEquals(6, shown.entered)
        // Pressed twice, and another key after that: it is one try with these six digits.
        val lock = lock
        lock.unlock()
        lock.unlock()
        lock.digit(1)
        quiet()
        assertEquals(null to listOf("work"), screen to told.takeLast(1))
        assertNotNull(now.working)
    }

    @Test
    fun `nothing is asked without a digit`() = locked {
        lock.unlock()
        quiet()
        assertEquals(null to false, shown.triesLeft to shown.busy)
    }

    @Test
    fun `whoever is locked out goes on where they were`() = onANewPhone {
        joins()
        assertEquals(EnrolDestination.FirstForms, screen)
        told.clear()
        // The office locks the app of everybody.
        server.order("c-1", """{"type":"lock"}""")
        now.working?.sendNow()
        pass(60_000)
        at<UnlockHolder>()
        unlocks()
        at<FirstFormsHolder>().goToForms()
        assertNull(screen)
        assertEquals(emptyList<String>(), told)
    }

    // ---- Wrong ones ----

    private fun Shell.triesWrong() {
        enter(OTHER_PIN, lock::digit)
        lock.unlock()
        quiet()
    }

    @Test
    fun `a wrong PIN says how many tries are left`() = locked {
        triesWrong()
        assertEquals(Triple(9, 0L, 0), Triple(shown.triesLeft, shown.waitMs, shown.entered))
        // That stays until the next answer, also when something else about people is read again.
        session.read()
        lock.digit(1)
        assertEquals(9, shown.triesLeft)
        lock.erase()
        triesWrong()
        assertEquals(8, shown.triesLeft)
        unlocks()
        assertNotNull(now.working)
    }

    @Test
    fun `whoever comes back later is told how many tries are left`() = locked {
        assertNull(shown.triesFromBefore)
        repeat(9) {
            triesWrong()
            pass(shown.waitMs)
        }
        // As long as the screen can say that the last PIN was wrong, it says that.
        assertEquals(1 to null, shown.triesLeft to shown.triesFromBefore)
        openAgain()
        assertEquals(null to 1, shown.triesLeft to shown.triesFromBefore)
        assertEquals(1, UnlockHolder(session, place, below.scope, this, time).state.value.triesFromBefore)
        unlocks()
        assertNotNull(now.working)
        openAgain()
        assertEquals(null to null, shown.triesLeft to shown.triesFromBefore)
    }

    @Test
    fun `the wait counts down by itself and then lets the next try through`() = locked {
        repeat(4) { triesWrong() }
        assertEquals(6 to 30_000L, shown.triesLeft to shown.waitMs)
        lock.digit(1)
        assertEquals(0, shown.entered)
        pass(1_000)
        assertEquals(29_000L, shown.waitMs)
        pass(28_500)
        assertEquals(1_000L, shown.waitMs)
        // Closing the app does not help.
        openAgain()
        assertEquals(1_000L, shown.waitMs)
        pass(1_000)
        assertEquals(0L, shown.waitMs)
        unlocks()
        assertNotNull(now.working)
    }

    @Test
    fun `the wait is there from the first picture on`() = locked {
        repeat(4) { triesWrong() }
        openAgain()
        assertEquals(30_000L, UnlockHolder(session, place, below.scope, this, time).state.value.waitMs)
    }

    @Test
    fun `after ten wrong PINs only a new code helps`() = locked {
        repeat(10) {
            triesWrong()
            pass(shown.waitMs)
        }
        assertTrue(shown.pinLost)
        assertEquals(0L, shown.waitMs)
        openAgain()
        assertTrue(shown.pinLost)
        unlocks()
        assertNull(now.working)
        assertTrue(shown.pinLost)

        // The same person joins again, and works in the new store.
        lock.join()
        val account = server.devices.values.single().account
        joins(below.link("Asim Pahar", account), OTHER_PIN)
        openAgain()
        assertEquals(false to 1, shown.pinLost to shown.people.size)
        unlocks(OTHER_PIN)
        assertNotNull(now.working)
    }

    // ---- Several people ----

    @Test
    fun `everybody has a PIN and tries of their own`() = onANewPhone {
        joins(below.link("Asim Pahar"))
        openAgain()
        lock.join()
        joins(below.link("Bela Nodi"), OTHER_PIN)
        openAgain()
        assertEquals("Bela Nodi", shown.person.name)
        assertEquals(listOf("Asim Pahar", "Bela Nodi"), shown.people.map { it.name })
        repeat(4) {
            enter(NEW_PIN, lock::digit)
            lock.unlock()
            quiet()
        }
        assertEquals(30_000L, shown.waitMs)

        lock.choose(shown.people.first().id)
        quiet()
        assertEquals("Asim Pahar", shown.person.name)
        assertEquals(Triple(null, null, 0L), shown.run { Triple(triesLeft, triesFromBefore, waitMs) })
        lock.digit(1)
        lock.choose(shown.people.last().id)
        quiet()
        assertEquals("Bela Nodi" to 0, shown.person.name to shown.entered)
        assertEquals(Triple(null, 6, 30_000L), shown.run { Triple(triesLeft, triesFromBefore, waitMs) })
        lock.choose(shown.people.first().id)
        quiet()
        unlocks()
        assertEquals("Asim Pahar", now.person?.name)
        assertEquals(person, now.person?.id)
    }

    // ---- The office empties the phone ----

    private suspend fun Shell.officeEmpties(device: String) {
        server.order("c-1", """{"type":"wipe","records":"send"}""", device)
        session.device.engine(checkNotNull(now.person).id).sendNow()
        pass(10 * 60_000)
    }

    @Test
    fun `when the phone is emptied while the PIN is typed, only joining is left`() = locked {
        enter("482", lock::digit)
        officeEmpties(server.devices.values.single().id)
        assertEquals(JoinState(Step(1, 3), emptied = true), at<JoinHolder>().state.value)
        assertEquals(0, now.people.size)
        joins(below.link("Asim Pahar"))
        assertNotNull(now.working)
    }

    @Test
    fun `the next person is told whose turn it is`() = onANewPhone {
        joins(below.link("Asim Pahar"))
        openAgain()
        lock.join()
        joins(below.link("Bela Nodi"), OTHER_PIN)
        openAgain()
        enter("735", lock::digit)
        officeEmpties(server.devices.values.last().id)
        assertEquals("Asim Pahar" to 0, shown.person.name to shown.entered)
        assertTrue(shown.emptied)
        unlocks()
        assertEquals("Asim Pahar", now.person?.name)
        assertNotNull(now.working)
    }

    @Test
    fun `also when the right PIN is being checked at that moment`() = locked {
        val engine = session.device.engine(checkNotNull(now.person).id)
        server.order("c-1", """{"type":"wipe","records":"send"}""", server.devices.values.single().id)
        enter(NEW_PIN, lock::digit)
        // The order is obeyed in the middle of opening the store.
        var isObeyed = false
        below.phone.databases.fault = {
            if (!isObeyed) {
                isObeyed = true
                below.scope.launch { engine.sendNow() }
            }
        }
        lock.unlock()
        pass(10 * 60_000)
        assertTrue(isObeyed)
        assertTrue(at<JoinHolder>().state.value.emptied)
        assertNull(now.working)
    }

    @Test
    fun `also in the middle of working`() = onANewPhone {
        joins()
        at<FirstFormsHolder>().goToForms()
        officeEmpties(server.devices.values.single().id)
        assertTrue(at<JoinHolder>().state.value.emptied)
    }

    // ---- Too long without the server ----

    @Test
    fun `after too long without the server only news from it open the store`() = locked {
        below.line = noNetwork
        below.phone.sleep(31 * 24 * 3_600_000L)
        session.device.shown()
        unlocks()
        assertTrue(shown.offlineTooLong)
        assertNull(now.working)

        val lock = lock
        lock.connect()
        lock.connect()
        quiet()
        assertTrue(shown.connecting)
        pass(10_000)
        assertFalse(shown.connecting)
        assertEquals(true to "no_connection", shown.offlineTooLong to shown.problem)

        below.direct()
        lock.connect()
        pass(5_000)
        assertEquals(Triple(false, null, false), Triple(shown.offlineTooLong, shown.problem, shown.connecting))
        unlocks()
        assertNotNull(now.working)
    }

    // ---- Faults ----

    @Test
    fun `a store that cannot be read says so, and no try is lost`() = locked {
        below.phone.databases.fault = { throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE) }
        unlocks()
        assertEquals("storage_unavailable" to false, shown.problem to shown.busy)
        below.phone.databases.fault = {}
        unlocks()
        assertNotNull(now.working)
    }

    @Test
    fun `a damaged name does not keep anybody out`() = locked {
        below.phone.databases.open("registry").write { it.execute("UPDATE people SET names = x'00'") }
        openAgain()
        assertEquals("" to true, shown.person.run { name to damaged })
        unlocks()
        assertNotNull(now.working)
    }

    // ---- What waits ----

    @Test
    fun `the lock says what still waits to be sent, and which drafts there are`() = onANewPhone {
        joins()
        val working = checkNotNull(now.working)
        server.addForm("form-1")
        working.sendNow()
        pass(2_000)
        below.line = noNetwork
        working.vault.newDraft(version = "form-1-v1", title = "Draft")
        working.finalise(working.vault.newDraft(version = "form-1-v1", title = "Finished"))
        openAgain()
        pass(5_000)
        assertEquals(1 to Unsent(1, RecordState.OFFLINE), shown.drafts to shown.unsent)
        // It goes while the app is locked, and the line goes with it.
        below.direct()
        lock.connect()
        pass(60_000)
        assertEquals(1 to null, shown.drafts to shown.unsent)
        assertEquals(1, server.packages.records.size)
    }

    @Test
    fun `what matters most to the person is said first`() {
        val quiet = SyncState(unsent = 0)
        assertNull(unsentOf(quiet))
        val three = quiet.copy(unsent = 3)
        assertEquals(Unsent(3, RecordState.WAITING), unsentOf(three))
        assertEquals(Unsent(3, RecordState.OFFLINE), unsentOf(three.copy(connection = Connection.OFFLINE)))
        assertEquals(Unsent(1, RecordState.ATTENTION), unsentOf(three.copy(attention = 1)))
        val sending = three.copy(
            activity = SyncState.Activity.SENDING,
            progress = mapOf("r" to RecordProgress(RecordProgress.State.SENDING, 1, 2, "", 0, false))
        )
        assertEquals(Unsent(3, RecordState.SENDING), unsentOf(sending))
    }
}
