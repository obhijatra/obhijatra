// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.sync.Line
import io.github.obhijatra.app.sync.device.sync.MadeUpServer
import io.github.obhijatra.app.sync.device.sync.always
import io.github.obhijatra.app.sync.device.sync.answer
import io.github.obhijatra.app.sync.device.sync.at
import io.github.obhijatra.app.sync.device.sync.loseAnswer
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.sync.times
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

/** Finding the server of a link, and joining it. */
class JoinCheckHolderTest {
    private val address = "https://survey.example.org"
    private val spent = "7KQ2MX4T9B"

    private val Shell.stage get() = at<JoinCheckHolder>().state.value.stage
    private val Shell.found get() = stage as JoinStage.Found

    private fun Shell.scans(link: String = below.link()): JoinCheckHolder {
        go(EnrolDestination.Scan)
        at<ScanHolder>().read(link)
        return at()
    }

    private fun Shell.types(code: String, server: String = "survey.example.org"): JoinCheckHolder {
        if (screen != EnrolDestination.TypeCode) go(EnrolDestination.TypeCode)
        joining.address.setTextAndPlaceCursorAtEnd(server)
        joining.code.setTextAndPlaceCursorAtEnd(code)
        at<JoinTypeHolder>().goOn()
        return at()
    }

    private fun Shell.asked(path: String) = server.log.count { it.endsWith(path) }

    private val nobodyAnswers: Line = { awaitCancellation() }

    // ---- Which server it is ----

    @Test
    fun `a scanned code is compared by the app, a typed one by the person`() = onANewPhone {
        scans()
        assertEquals(JoinStage.Found("Test Organisation", address, null), stage)
        val code = server.newCode()
        types(code)
        assertEquals(linkIn(server.link(code))?.fingerprint?.take(12), found.fingerprint)
    }

    @Test
    fun `the screen says at once whom it asks, and after a while that it takes long`() = onANewPhone {
        val late = 6_000L
        below.between { next ->
            {
                delay(late)
                next(it)
            }
        }
        val check = scans()
        assertEquals(JoinStage.Asking(address), check.state.value.stage)
        pass(SLOW_AFTER_MS - 1)
        assertEquals(JoinStage.Asking(address), check.state.value.stage)
        pass(1)
        assertEquals(JoinStage.Asking(address, slow = true), check.state.value.stage)
        pass(late)
        assertFalse(found.slow)
    }

    @Test
    fun `without a connection the same link can be asked again`() = onANewPhone {
        below.line = noNetwork
        val check = scans()
        assertEquals(JoinStage.Unanswered(address, "no_connection"), check.state.value.stage)
        below.direct()
        below.between { next ->
            {
                delay(100)
                next(it)
            }
        }
        check.askAgain()
        // Not the old answer until there is a new one.
        assertEquals(JoinStage.Asking(address), stage)
        pass(200)
        assertEquals("Test Organisation", found.name)
    }

    @Test
    fun `whoever mistyped the address finds what was typed`() = onANewPhone {
        val code = server.newCode()
        val check = types(code, "servey.example.org")
        assertTrue(check.state.value.stage is JoinStage.Unanswered)
        check.stop()
        val typed = at<JoinTypeHolder>().state.value
        assertEquals("servey.example.org", typed.address.text.toString())
        assertEquals(code, typed.code.text.toString())
        types(code)
        assertEquals("Test Organisation", found.name)
    }

    @Test
    fun `another server than the code promised cannot be joined`() = onANewPhone {
        val link = below.link()
        server.key = TestKey.make()
        val check = scans(link)
        assertEquals(JoinStage.Unanswered(address, "wrong_site"), check.state.value.stage)
        check.join()
        check.stop()
        at<JoinHolder>()
        assertNull(joining.link.value)
        assertEquals(0, asked("enrol"))
    }

    @Test
    fun `whoever sees another fingerprint is told not to go on`() = onANewPhone {
        val check = types(server.newCode())
        check.different()
        assertEquals(JoinStage.Different, stage)
        check.join()
        assertEquals(JoinStage.Different, stage)
        check.stop()
        at<JoinHolder>()
        assertEquals("", joining.address.text.toString())
        assertEquals("", joining.code.text.toString())
        assertEquals(0, asked("enrol"))
    }

    @Test
    fun `a link that comes meanwhile takes the place of the one before`() = onANewPhone {
        val check = scans()
        val other = MadeUpServer({ server.now }, "https://other.example.org")
        below.between { next -> { r -> if (r.url.startsWith(other.url)) other.handle(r) else next(r) } }
        val link = other.link(other.newCode())
        opensLink(link)
        assertEquals("https://other.example.org", found.address)
        // The same one once more asks nobody again.
        val before = other.log.size
        opensLink(link)
        assertEquals(before, other.log.size)
        assertSame(check, holder)
        check.join()
        at<ChoosePinHolder>()
        assertEquals(1, other.devices.size)
        assertEquals(0, server.devices.size)
    }

    /** Otherwise nobody would compare the letters of the typed address: the link that came last needs no such step. */
    @Test
    fun `a link that comes together with the answer about a typed code takes its place as well`() {
        for (later in 0..12) {
            onANewPhone {
                val other = MadeUpServer({ server.now }, "https://other.example.org")
                val link = below.link()
                below.between { next ->
                    { r ->
                        if (r.url.startsWith(other.url)) {
                            place.launch {
                                repeat(later) { yield() }
                                joining.offer(link)
                            }
                            other.handle(r)
                        } else {
                            next(r)
                        }
                    }
                }
                types(other.newCode(), "other.example.org")
                assertEquals("$later steps later", JoinStage.Found("Test Organisation", address), stage)
            }
        }
    }

    // ---- Joining it ----

    @Test
    fun `pressing twice joins once`() = onANewPhone {
        val check = scans()
        check.join()
        check.join()
        at<ChoosePinHolder>()
        assertEquals(1, asked("enrol"))
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `a code that nobody can use any more says so, scanned or typed`() = onANewPhone {
        val scanned = scans(server.link(spent))
        scanned.join()
        assertEquals("code_invalid", found.problem)
        scanned.stop()
        at<JoinHolder>()

        val typed = types(spent)
        typed.join()
        assertEquals("code_invalid", found.problem)
        typed.stop()
        // The address was right, so only the code is typed again.
        assertEquals("survey.example.org", at<JoinTypeHolder>().state.value.address.text.toString())
        assertEquals("", at<JoinTypeHolder>().state.value.code.text.toString())
        types(server.newCode()).join()
        at<ChoosePinHolder>()
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `a code that another phone has used is spent as well`() = onANewPhone {
        val link = below.link()
        val first = scans(link)
        first.join()
        choosesPin()
        // As if this were another phone: a store of its own, and so other keys.
        go(EnrolDestination.Scan)
        scans(link).join()
        assertEquals("code_invalid", found.problem)
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `a pasted link whose code is spent is gone from the box`() = onANewPhone {
        types("", server.link(spent)).join()
        assertEquals("code_invalid", found.problem)
        at<JoinCheckHolder>().stop()
        assertEquals("", at<JoinTypeHolder>().state.value.address.text.toString())
    }

    @Test
    fun `when the answer is lost the same keys are used again`() = onANewPhone {
        val check = scans()
        below.between(at("POST", "/enrol", times(1, loseAnswer)))
        check.join()
        assertEquals("no_connection", found.problem)
        assertFalse(found.joining)
        assertEquals(1, server.devices.size)

        // That attempt has used up the code, and it still works for the same keys.
        check.join()
        at<ChoosePinHolder>()
        assertEquals(1, server.devices.size)
        assertEquals("Test Collector", now.unfinished?.person)
    }

    @Test
    fun `also when the app was closed after the answer was lost`() = onANewPhone({ languageChosen = true }) {
        val link = below.link()
        below.between(at("POST", "/enrol", loseAnswer))
        scans(link).join()
        assertEquals("no_connection", found.problem)
        below.direct()
        openAgain()
        at<JoinHolder>()
        scans(link).join()
        choosesPin()
        at<FirstFormsHolder>()
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `whatever the server answers, the person may try again`() = onANewPhone {
        val check = scans()
        for ((status, code) in listOf(429 to "too_many_attempts", 500 to "server_error")) {
            val refusal = always { answer(status, """{"code":"$code"}""") }
            below.between(at("POST", "/enrol", refusal))
            check.join()
            pass(SLOW_AFTER_MS)
            assertEquals(code, found.problem)
            assertFalse(found.joining || found.slow)
            below.direct()
        }
        check.join()
        at<ChoosePinHolder>()
    }

    @Test
    fun `whoever does not want to wait any longer may ask again later`() = onANewPhone {
        val check = scans()
        below.between(at("POST", "/enrol") { nobodyAnswers })
        check.join()
        pass(SLOW_AFTER_MS)
        assertTrue(found.joining && found.slow)
        check.stopWaiting()
        assertEquals(JoinStage.Found("Test Organisation", address, null), stage)
        below.direct()
        check.join()
        at<ChoosePinHolder>()
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `a full phone says so before the code is used`() = onANewPhone {
        val check = scans()
        diskIsFull(true)
        check.join()
        assertEquals("storage_full", found.problem)
        assertEquals(0, asked("enrol"))
        diskIsFull(false)
        check.join()
        at<ChoosePinHolder>()
    }
}
