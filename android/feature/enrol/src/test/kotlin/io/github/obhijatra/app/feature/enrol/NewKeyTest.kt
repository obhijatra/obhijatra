// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.sync.MadeUpServer
import io.github.obhijatra.app.sync.device.sync.always
import io.github.obhijatra.app.sync.device.sync.answer
import io.github.obhijatra.app.sync.device.sync.at
import io.github.obhijatra.app.sync.device.sync.loseAnswer
import io.github.obhijatra.app.sync.device.sync.times
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Joining a site that somebody on this phone has joined already, at a server with a key that is new to the phone. */
class NewKeyTest {
    private val Shell.stage get() = at<JoinCheckHolder>().state.value.stage
    private val question = JoinStage.NewKey("Test Organisation")
    private val who = setOf("GET /osp/v1/site")

    /** Whoever has made the code says that his server is this site. It may be the office, or anybody. */
    private fun Shell.other(site: String = server.id): MadeUpServer {
        val other = MadeUpServer({ server.now }, "https://other.example.org", site)
        below.between { next -> { r -> if (r.url.startsWith(other.url)) other.handle(r) else next(r) } }
        return other
    }

    private fun MadeUpServer.link() = link(newCode(name = "Bela Nodi"))

    private fun Shell.scans(link: String): JoinCheckHolder {
        go(EnrolDestination.Scan)
        at<ScanHolder>().read(link)
        return at()
    }

    private fun Shell.types(server: MadeUpServer): JoinCheckHolder {
        go(EnrolDestination.TypeCode)
        joining.address.setTextAndPlaceCursorAtEnd(server.url)
        joining.code.setTextAndPlaceCursorAtEnd(server.newCode(name = "Bela Nodi"))
        at<JoinTypeHolder>().goOn()
        return at()
    }

    /** As long as somebody needs at least to see what is asked. */
    private suspend fun Shell.reads() = pass(READ_WITHIN.inWholeMilliseconds)

    private fun Shell.everything() = below.phone.folder.walk().filter { it.isFile }
        .associate { it.name to sha256(it.readBytes()) } + below.phone.keys.names().associateWith { "a key" }

    /** Somebody has joined, and the app has come to rest. */
    private fun withSomebodyHere(test: suspend Shell.() -> Unit) = onANewPhone {
        joins(below.link("Asim Pahar"))
        pass(60_000)
        test()
    }

    @Test
    fun `is asked about after the letters are compared and before the code goes, scanned or typed`() {
        for (isTyped in listOf(false, true)) {
            withSomebodyHere {
                val other = other()
                val check = if (isTyped) types(other) else scans(other.link())
                assertEquals(isTyped, (stage as JoinStage.Found).fingerprint != null)
                check.join()
                assertEquals(question, stage)
                quiet()
                assertEquals(who, other.log.toSet())

                reads()
                check.trust()
                choosesPin(Shell.OTHER_PIN)
                at<FirstFormsHolder>()
                assertEquals(listOf("Asim Pahar", "Bela Nodi"), now.people.map { it.name })
                assertEquals(1, other.devices.size)
            }
        }
    }

    @Test
    fun `changes nothing for anybody when the person does not join`() = withSomebodyHere {
        val other = other()
        val before = everything()
        val check = scans(other.link())
        check.join()
        reads()
        check.stop()
        at<JoinHolder>()
        assertNull(joining.link.value)
        assertEquals(before, everything())
        assertNull(now.unfinished)
        assertEquals(who, other.log.toSet())
    }

    @Test
    fun `is no question for the same key`() = withSomebodyHere {
        scans(below.link("Bela Nodi")).join()
        at<ChoosePinHolder>()
    }

    /** A second tap comes down where the first button of the question stands by then. */
    @Test
    fun `is not answered by a second tap on the button before`() = withSomebodyHere {
        val check = scans(other().link())
        check.join()
        check.join()
        check.stop()
        check.trust()
        assertEquals(question, stage)
        pass(READ_WITHIN.inWholeMilliseconds - 1)
        check.stop()
        assertEquals(question, stage)
        pass(1)
        // And the answer counts once.
        check.trust()
        check.trust()
        at<ChoosePinHolder>()
    }

    @Test
    fun `is asked about once, however often the same code has to be tried`() = withSomebodyHere {
        val other = other()
        val check = scans(other.link())
        below.between(at("POST", "/enrol", times(1, loseAnswer)))
        check.join()
        reads()
        check.trust()
        quiet()
        assertEquals("no_connection", (stage as JoinStage.Found).problem)
        check.join()
        at<ChoosePinHolder>()
        assertEquals(1, other.devices.size)
    }

    @Test
    fun `is asked about again for another code`() = withSomebodyHere {
        val other = other()
        val check = scans(other.link())
        below.between(at("POST", "/enrol", always { answer(410, """{"code":"code_invalid"}""") }))
        check.join()
        reads()
        check.trust()
        quiet()
        assertEquals("code_invalid", (stage as JoinStage.Found).problem)
        opensLink(other.link())
        assertEquals(JoinStage.Found("Test Organisation", other.url), stage)
        check.join()
        assertEquals(question, stage)
        // Nor does a yes to this one count for the next.
        opensLink(below.link())
        assertEquals(JoinStage.Found("Test Organisation", server.url), stage)
    }

    /** No button of this page could do anything any more: what it was about is gone. */
    @Test
    fun `gives way to the choice when somebody hands over a text without a link`() = withSomebodyHere {
        val other = other()
        for (isAsked in listOf(false, true)) {
            val check = scans(other.link())
            if (isAsked) check.join()
            opensLink("Please join our survey")
            at<JoinHolder>()
        }
        assertEquals(who, other.log.toSet())
    }

    /** The screen is filled anew when it is come back to after the lock, or after another screen. */
    @Test
    fun `is still asked about when the screen is filled anew`() = withSomebodyHere {
        val check = scans(other().link())
        check.join()
        session.lock()
        quiet()
        assertEquals(question, stage)
        val again = enrol.fill(EnrolDestination.CheckServer, place) as JoinCheckHolder
        quiet()
        assertEquals(question, again.state.value.stage)
        again.stop()
        assertEquals("nobody has read it yet", EnrolDestination.CheckServer, screen)
        reads()
        again.trust()
        at<ChoosePinHolder>()
    }

    @Test
    fun `leaves nothing behind when the app is closed at the question`() = withSomebodyHere {
        val other = other()
        val before = everything()
        scans(other.link()).join()
        assertEquals(question, stage)
        openAgain()
        at<UnlockHolder>()
        assertNull(joining.link.value)
        assertEquals(before, everything())
        assertEquals(who, other.log.toSet())
    }

    /** At first he says that he is somebody else. Then the phone refuses, and the question comes all the same. */
    @Test
    fun `is asked about when the server names the site only as the code is on its way`() = withSomebodyHere {
        val other = other(site = uuid())
        val late = MadeUpServer({ server.now }, other.url, server.id).apply { key = other.key }
        below.between { next ->
            { r -> if (r.url.startsWith(late.url) && other.log.isNotEmpty()) late.handle(r) else next(r) }
        }
        val check = scans(other.link())
        assertEquals(JoinStage.Found("Test Organisation", other.url), stage)
        check.join()
        assertEquals(question, stage)
        assertEquals(listOf(who, who), listOf(other.log.toSet(), late.log.toSet()))
        reads()
        check.stop()
        at<JoinHolder>()
        assertNull(now.unfinished)
    }
}
