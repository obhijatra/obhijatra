// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.feature.enrol.Shell.Companion.NEW_PIN
import io.github.obhijatra.app.feature.enrol.Shell.Companion.OTHER_PIN
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import kotlinx.coroutines.cancel
import kotlinx.coroutines.isActive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Choosing a PIN for a place whose code has been used, also after the app was closed in between. */
class ChoosePinHolderTest {
    private val Shell.choosing get() = at<ChoosePinHolder>()
    private val Shell.shown get() = choosing.state.value

    private fun Shell.joinsUpToThePin(name: String = "Asim Pahar"): ChoosePinHolder {
        go(EnrolDestination.Scan)
        at<ScanHolder>().read(below.link(name))
        at<JoinCheckHolder>().join()
        return at()
    }

    private fun Shell.enters(pin: String) {
        enter(pin, choosing::digit)
        choosing.enter()
    }

    // ---- The rules ----

    @Test
    fun `the rules are asked in the order of the browser app`() = onANewPhone {
        val choosing = joinsUpToThePin()
        assertEquals(ChoosePinState(Step(3, 4), "Asim Pahar", least = 6), shown)
        // Nothing happens to digits before somebody has asked to choose.
        choosing.digit(1)
        choosing.enter()
        assertEquals(PinStage.WHY to 0, shown.stage to shown.entered)
        choosing.begin()

        choosing.enter()
        assertEquals(PinFault.TOO_SHORT, shown.fault)
        // Too short and too simple: too short comes first.
        enters("12345")
        assertEquals(PinFault.TOO_SHORT, shown.fault)
        for (simple in listOf("123456", "777777", "987654")) {
            enters(simple)
            assertEquals(simple, PinFault.TOO_SIMPLE to 0, shown.fault to shown.entered)
        }
        choosing.digit(4)
        assertEquals(null to 1, shown.fault to shown.entered)
        choosing.erase()
        assertEquals(0, shown.entered)

        enters(NEW_PIN)
        assertEquals(PinStage.AGAIN to 0, shown.stage to shown.entered)
        enters(OTHER_PIN)
        assertEquals(Triple(PinStage.AGAIN, PinFault.NOT_THE_SAME, 0), Triple(shown.stage, shown.fault, shown.entered))
        // The first one still counts.
        enters(NEW_PIN)
        at<FirstFormsHolder>()
        openAgain()
        unlocks(OTHER_PIN)
        assertNull(now.working)
        unlocks(NEW_PIN)
        assertNotNull(now.working)
    }

    @Test
    fun `beginning anew forgets the first one`() = onANewPhone {
        val choosing = joinsUpToThePin()
        choosing.begin()
        enters(NEW_PIN)
        enter("73", choosing::digit)
        choosing.startOver()
        assertEquals(PinStage.NEW to 0, shown.stage to shown.entered)
        enters(OTHER_PIN)
        enters(OTHER_PIN)
        at<FirstFormsHolder>()
        openAgain()
        unlocks(OTHER_PIN)
        assertNotNull(now.working)
    }

    // ---- Making the store ----

    @Test
    fun `pressing twice makes one store`() = onANewPhone {
        val choosing = joinsUpToThePin()
        choosing.begin()
        enters(NEW_PIN)
        enters(NEW_PIN)
        choosing.enter()
        choosing.digit(1)
        choosing.back()
        choosing.stopJoining()
        assertTrue(choosing.state.value.busy)
        at<FirstFormsHolder>()
        assertEquals(1, now.people.size)
        assertNotNull(now.working)
    }

    @Test
    fun `a full phone says so, and the second entry is enough afterwards`() = onANewPhone {
        val choosing = joinsUpToThePin()
        choosing.begin()
        enters(NEW_PIN)
        diskIsFull(true)
        enters(NEW_PIN)
        assertEquals("storage_full", shown.problem)
        assertEquals(Triple(PinStage.AGAIN, false, 0), Triple(shown.stage, shown.busy, shown.entered))
        assertEquals(0, now.people.size)
        diskIsFull(false)
        enters(NEW_PIN)
        at<FirstFormsHolder>()
        assertEquals(1, now.people.size)
    }

    /** The store is made, and then the list of those who still lack a PIN cannot be read so many times. */
    private fun Shell.failsAfterwards(times: Int) {
        var isMade = false
        var left = times
        below.phone.databases.fault = { sql ->
            if ("enrolments" in sql) {
                if (sql.startsWith("DELETE")) {
                    isMade = true
                } else if (isMade && left-- > 0) {
                    throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE)
                }
            }
        }
    }

    @Test
    fun `when only opening the new store fails its lock takes the new PIN`() = onANewPhone {
        val choosing = joinsUpToThePin()
        choosing.begin()
        enters(NEW_PIN)
        failsAfterwards(times = 1)
        enters(NEW_PIN)
        at<UnlockHolder>()
        assertNull(joining.enrolment)
        unlocks(NEW_PIN)
        assertEquals("Asim Pahar", now.person?.name)
        assertNotNull(now.working)
    }

    @Test
    fun `also when nobody can tell at first whether it was made`() = onANewPhone {
        val choosing = joinsUpToThePin()
        choosing.begin()
        enters(NEW_PIN)
        failsAfterwards(times = 8)
        enters(NEW_PIN)
        assertEquals("storage_unavailable", shown.problem)
        below.phone.databases.fault = {}
        enters(NEW_PIN)
        at<UnlockHolder>()
        assertEquals(1, now.people.size)
        unlocks(NEW_PIN)
        assertNotNull(now.working)
    }

    @Test
    fun `the store is made to its end when the screen goes meanwhile`() = onANewPhone {
        val choosing = joinsUpToThePin()
        choosing.begin()
        enters(NEW_PIN)
        // The screen goes at the moment in which the first line is written.
        below.phone.databases.fault = { sql -> if (sql.startsWith("INSERT")) place.cancel() }
        enters(NEW_PIN)
        quiet()
        assertFalse(place.isActive)
        assertEquals("Asim Pahar", now.person?.name)
        assertNotNull(now.working)
        // Whoever comes back to that screen is led on.
        go(EnrolDestination.FirstForms)
        go(EnrolDestination.ChoosePin)
        choosesPin()
        assertNull(screen)
    }

    // ---- Between joining and the PIN ----

    @Test
    fun `an app that was closed begins again with the PIN`() = onANewPhone({ languageChosen = true }) {
        joinsUpToThePin().begin()
        enters(NEW_PIN)
        openAgain()
        assertEquals(ChoosePinState(Step(3, 4), "Asim Pahar", least = 6), shown)
        assertEquals(0, server.log.count { it.endsWith("sync") })
        choosesPin()
        at<FirstFormsHolder>().goToForms()
        assertNull(screen)
        assertNull(now.unfinished)
        assertEquals("Asim Pahar", now.person?.name)
    }

    @Test
    fun `also on a phone of others, and a link that comes meanwhile takes nobody away`() = onANewPhone {
        joins(below.link("Bela Nodi"))
        go(EnrolDestination.Join)
        joinsUpToThePin("Asim Pahar")
        openAgain()
        assertEquals("Asim Pahar" to Step(2, 3), shown.name to shown.step)
        opensLink(below.link("Somebody Else"))
        assertEquals("Asim Pahar", shown.name)
        choosesPin(OTHER_PIN)
        at<FirstFormsHolder>().goToForms()
        assertNull(screen)
        assertFalse(joining.offered)
        assertEquals("Asim Pahar", now.person?.name)
        assertEquals(2, now.people.size)
    }

    // ---- Not joining after all ----

    @Test
    fun `whoever does not want to join gives up the place`() = onANewPhone({ languageChosen = true }) {
        val choosing = joinsUpToThePin()
        choosing.stopJoining()
        at<JoinHolder>()
        assertNull(now.unfinished)
        assertNull(joining.enrolment)
        openAgain()
        at<JoinHolder>()
    }

    @Test
    fun `on a phone of others that leads back to their lock`() = onANewPhone {
        joins()
        openAgain()
        at<UnlockHolder>().join()
        joinsUpToThePin("Bela Nodi").stopJoining()
        at<UnlockHolder>()
        assertEquals(listOf("Test Collector"), now.people.map { it.name })
    }

    @Test
    fun `when that fails the place stays, and the screen says why`() = onANewPhone {
        val choosing = joinsUpToThePin()
        below.phone.databases.fault = { sql ->
            if (sql.startsWith("DELETE")) throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE)
        }
        choosing.stopJoining()
        assertEquals("storage_unavailable", shown.problem)
        assertEquals(PinStage.WHY to false, shown.stage to shown.busy)
        below.phone.databases.fault = {}
        choosesPin()
        at<FirstFormsHolder>()
    }
}
