// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.feature.enrol.Shell.Companion.NEW_PIN
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.sync.always
import io.github.obhijatra.app.sync.device.sync.answer
import io.github.obhijatra.app.sync.device.sync.at
import io.github.obhijatra.app.sync.device.sync.noNetwork
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The forms that come after joining, over a line that may be bad. */
class FirstFormsHolderTest {
    private val Shell.shown get() = at<FirstFormsHolder>().state.value

    /** Long enough for what the phone does by itself after joining. */
    private suspend fun Shell.waits() = pass(20_000)

    /** Somebody joins, and the first forms are shown at this moment. */
    private fun joined(before: Shell.() -> Unit = {}, test: suspend Shell.() -> Unit) = onANewPhone {
        go(EnrolDestination.Scan)
        at<ScanHolder>().read(below.link("Asim Pahar"))
        at<JoinCheckHolder>().join()
        at<ChoosePinHolder>()
        before()
        choosesPin()
        test()
    }

    @Test
    fun `nothing is said about forms before the server has told`() = joined({ server.addForm("form-1") }) {
        assertEquals("Asim Pahar" to Step(4, 4), shown.name to shown.step)
        assertNull(shown.forms)
        assertFalse(shown.offline || shown.looking)
        assertNull(shown.problem)
    }

    @Test
    fun `the forms arrive by themselves, and those that come later as well`() = joined({
        server.addForm("form-1", """{"name":"Household visit","titles":{"bn":"খানা পরিদর্শন"}}""")
    }) {
        waits()
        val form = checkNotNull(shown.forms).single()
        assertEquals(ComingForm("Household visit", true, 0, mapOf("bn" to "খানা পরিদর্শন")), form)
        assertTrue(shown.whole > 0)
        assertEquals(shown.whole, shown.fetched)

        // The office publishes another one while the screen is open.
        server.addForm("form-2", """{"name":"Water point"}""", xform = "<h:html>water</h:html>")
        now.working?.sendNow()
        waits()
        assertEquals(setOf("Household visit", "Water point"), shown.forms?.map { it.name }?.toSet())
        server.delete("form", "form-1")
        now.working?.sendNow()
        waits()
        assertEquals(listOf("Water point"), shown.forms?.map { it.name })
        at<FirstFormsHolder>().goToForms()
        assertNull(screen)
    }

    @Test
    fun `a form whose files do not come yet is there, and says how much is missing`() = joined({
        server.addForm("form-1", xform = "x".repeat(5_000))
        below.between(at("GET", "/blobs", always { answer(500) }))
    }) {
        waits()
        val form = checkNotNull(shown.forms).single()
        assertEquals(false to 5_000L, form.ready to form.missing)
        assertEquals(0L to 5_000L, shown.fetched to shown.whole)
        assertEquals("server_error", shown.problem)
        below.direct()
        at<FirstFormsHolder>().lookNow()
        waits()
        assertTrue(checkNotNull(shown.forms).single().ready)
        assertEquals(5_000L, shown.fetched)
        assertNull(shown.problem)
    }

    @Test
    fun `a server without forms for this person says so`() = joined {
        waits()
        assertEquals(emptyList<ComingForm>(), shown.forms)
        assertEquals(0L to 0L, shown.fetched to shown.whole)
    }

    // ---- The line ----

    @Test
    fun `without a connection the screen says that, and goes on when there is one`() = joined({
        server.addForm("form-1")
        below.line = noNetwork
    }) {
        waits()
        assertTrue(shown.offline)
        assertNull(shown.forms)
        // That there is no connection has a page of its own. It is no fault.
        assertNull(shown.problem)
        at<FirstFormsHolder>().lookNow()
        waits()
        assertFalse(shown.looking)
        assertNull(shown.problem)
        below.direct()
        at<FirstFormsHolder>().lookNow()
        waits()
        assertFalse(shown.offline)
        assertEquals(1, shown.forms?.size)
    }

    @Test
    fun `the phone knows at once that it is in flight mode, or on mobile data`() = joined {
        below.phone.network.facts.value = NetworkFacts(offline = true, metered = false, id = "")
        quiet()
        assertTrue(shown.offline)
        below.phone.network.facts.value = NetworkFacts(offline = false, metered = true, id = "mobile")
        waits()
        assertEquals(false to true, shown.offline to shown.metered)
    }

    @Test
    fun `a form with a large file that waits for Wi-Fi says so, and comes over mobile data when asked`() = joined({
        below.phone.network.facts.value = NetworkFacts(offline = false, metered = true, id = "mobile")
        server.describe("""{"media_network":"wifi"}""")
        val film = server.addFile(ByteArray(2_000_000) { (it % 251).toByte() }).toString().removePrefix("{")
        server.addForm("form-1", """{"attachments":[{"name":"how.mp4","type":"video/mp4",$film]}""")
    }) {
        waits()
        assertTrue(shown.waitsForWifi)
        assertEquals(listOf(true to 2_000_000L), shown.forms?.map { it.held to it.missing })
        // Looking again does not help, and does not cost anything either.
        at<FirstFormsHolder>().lookNow()
        waits()
        assertTrue(shown.waitsForWifi)
        at<FirstFormsHolder>().fetchOverMobileData()
        waits()
        assertFalse(shown.waitsForWifi)
        assertTrue(checkNotNull(shown.forms).single().ready)
    }

    @Test
    fun `asking twice asks once`() = joined({ server.addForm("form-1") }) {
        waits()
        val before = server.log.size
        val holder = at<FirstFormsHolder>()
        holder.lookNow()
        holder.lookNow()
        waits()
        val once = server.log.size - before
        holder.lookNow()
        waits()
        assertEquals(once, server.log.size - before - once)
        assertFalse(shown.looking)
    }

    @Test
    fun `a server that refuses this phone is named as the reason`() = joined({ server.revoke() }) {
        waits()
        assertEquals("device_revoked", shown.problem)
    }

    // ---- The store ----

    @Test
    fun `a store that cannot be read says so until it can`() = joined({ server.addForm("form-1") }) {
        waits()
        below.phone.databases.fault = { throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE) }
        at<FirstFormsHolder>().lookNow()
        waits()
        assertEquals("storage_unavailable", shown.problem)
        // What was known stays.
        assertEquals(1, shown.forms?.size)
        below.phone.databases.fault = {}
        at<FirstFormsHolder>().lookNow()
        waits()
        assertNull(shown.problem)
    }

    @Test
    fun `the forms go on coming while the app is locked, and are there afterwards`() = joined({
        server.addForm("form-1")
    }) {
        session.lock()
        waits()
        at<UnlockHolder>()
        unlocks(NEW_PIN)
        waits()
        assertEquals(1, shown.forms?.size)
        assertNull(shown.problem)
    }
}
