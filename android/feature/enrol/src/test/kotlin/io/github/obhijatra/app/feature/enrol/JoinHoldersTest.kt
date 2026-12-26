// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.files.Choice
import io.github.obhijatra.app.capture.files.FileProblem
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import java.io.IOException
import java.io.InputStream
import kotlinx.coroutines.CompletableDeferred
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** From the first start to a link: a language, the camera, a photo, the keyboard, and links from other apps. */
class JoinHoldersTest {
    @Test
    fun `a new phone asks for a language and then how to join`() = onANewPhone {
        at<LanguageHolder>().choose(Language.BANGLA)
        assertEquals(listOf("language BANGLA"), told)
        assertEquals(JoinState(Step(2, 4)), at<JoinHolder>().state.value)

        // Changing one's mind about the language is possible as long as nobody has joined.
        at<JoinHolder>().back()
        at<LanguageHolder>().choose(Language.ENGLISH)
        at<JoinHolder>().scan()
        assertEquals(ScanState(Step(2, 4)), at<ScanHolder>().state.value)
        at<ScanHolder>().type()
        assertEquals(Step(2, 4), at<JoinTypeHolder>().state.value.step)
        at<JoinTypeHolder>().back()
        at<JoinHolder>()
    }

    @Test
    fun `whoever joins on a phone of others counts three steps and may go back to the lock`() = onANewPhone {
        joins()
        openAgain()
        at<UnlockHolder>().join()
        assertEquals(JoinState(Step(1, 3), others = true), at<JoinHolder>().state.value)
        at<JoinHolder>().back()
        at<UnlockHolder>()
    }

    // ---- The camera ----

    @Test
    fun `the first code that is a link leads on, and any other stops the camera`() = onANewPhone {
        go(EnrolDestination.Scan)
        val scan = at<ScanHolder>()
        scan.read("4006381333931")
        assertEquals(ScanProblem.OTHER_CODE, scan.state.value.problem)

        // The camera had seen this one before it was switched off.
        scan.read(below.link())
        assertEquals(EnrolDestination.Scan, screen)
        scan.again()
        assertNull(scan.state.value.problem)
        val link = below.link()
        scan.read(link)
        assertEquals(linkIn(link), joining.link.value)
        at<JoinCheckHolder>()
    }

    private val photo = Choice.Chosen(
        object : CapturedFile {
            override val name = "code.jpg"
            override val type = "image/jpeg"
            override val size = 3L

            override fun open(): InputStream = ByteArray(3).inputStream()
        }
    )

    private fun Shell.scanning(codeIn: suspend (CapturedFile) -> String?) =
        ScanHolder(session, joining, place, this, codeIn)

    @Test
    fun `a photo of a code does the same`() = onANewPhone {
        val link = below.link()
        val answer = CompletableDeferred<String?>()
        var looked = 0
        val scan = scanning {
            looked++
            answer.await()
        }
        scan.photo(photo)
        scan.photo(photo)
        quiet()
        assertTrue(scan.state.value.busy)
        assertEquals(1, looked)
        answer.complete(link)
        quiet()
        assertEquals(linkIn(link), joining.link.value)
        at<JoinCheckHolder>()
    }

    @Test
    fun `a photo that helps nobody says why`() = onANewPhone {
        fun sees(problem: ScanProblem, codeIn: () -> String?) {
            val scan = scanning { codeIn() }
            scan.photo(photo)
            quiet()
            assertEquals(ScanState(scan.state.value.step, problem), scan.state.value)
        }
        sees(ScanProblem.NOTHING_IN_PHOTO) { null }
        sees(ScanProblem.OTHER_CODE) { "4006381333931" }
        sees(ScanProblem.PHOTO_UNREADABLE) { throw IOException("no picture") }
        sees(ScanProblem.PHOTO_UNREADABLE) { throw OutOfMemoryError() }
        val scan = scanning { null }
        scan.photo(Choice.Refused(FileProblem.TooLarge))
        assertEquals(ScanProblem.PHOTO_UNREADABLE, scan.state.value.problem)
        assertNull(joining.link.value)
    }

    // ---- The keyboard ----

    private fun Shell.types(address: String, code: String = ""): JoinTypeState {
        if (screen != EnrolDestination.TypeCode) go(EnrolDestination.TypeCode)
        val typing = at<JoinTypeHolder>()
        typing.state.value.address.setTextAndPlaceCursorAtEnd(address)
        typing.state.value.code.setTextAndPlaceCursorAtEnd(code)
        typing.goOn()
        return typing.state.value
    }

    @Test
    fun `an address and a code are read as people write them`() = onANewPhone {
        assertEquals("bad_code", types("survey.example.org", "7KQ2M").problem)
        assertEquals("bad_link", types("http://survey.example.org", "7KQ2M-X4T9B").problem)
        assertEquals("bad_link", types("", "7KQ2M-X4T9B").problem)
        assertEquals("bad_link", types("https://survey.example.org/collect/#e=7KQ2MX4T9B.short").problem)
        assertEquals(EnrolDestination.TypeCode, screen)
        assertNull(joining.link.value)

        assertNull(types(" Survey.Example.org/ ", "7kq2m x4t9b").problem)
        assertEquals(EnrolmentLink("https://survey.example.org", "7KQ2MX4T9B", ""), joining.link.value)
        at<JoinCheckHolder>()
    }

    @Test
    fun `a whole link or message in the box for the address needs no code`() = onANewPhone {
        val link = below.link()
        types("Hello! Please join here: $link. Thank you!")
        assertEquals(linkIn(link), joining.link.value)
        // It says itself which server it means, so the person has nothing to compare.
        val found = at<JoinCheckHolder>().state.value.stage as JoinStage.Found
        assertNull(found.fingerprint)
    }

    @Test
    fun `what was typed is still there after a look at another way`() = onANewPhone {
        types("survey.example.org", "7KQ2M")
        at<JoinTypeHolder>().back()
        at<JoinHolder>().scan()
        at<ScanHolder>().type()
        val state = at<JoinTypeHolder>().state.value
        assertEquals("survey.example.org", state.address.text.toString())
        assertEquals("7KQ2M", state.code.text.toString())
        // But nobody finds it who begins anew.
        at<JoinTypeHolder>().back()
        at<JoinHolder>().back()
        go(EnrolDestination.TypeCode)
        assertEquals("", at<JoinTypeHolder>().state.value.address.text.toString())
        assertEquals("", at<JoinTypeHolder>().state.value.code.text.toString())
    }

    // ---- Links from outside ----

    @Test
    fun `a link opens the app at its server, after the language`() = onANewPhone {
        val link = below.link()
        opensLink("Join us: $link")
        at<LanguageHolder>().choose(Language.BANGLA)
        assertTrue(at<JoinCheckHolder>().state.value.stage is JoinStage.Found)
        assertEquals(linkIn(link), joining.link.value)
        assertFalse(joining.offered)
        at<JoinCheckHolder>().join()
        choosesPin()
        at<FirstFormsHolder>()
    }

    @Test
    fun `something else than a link leads to the choice`() = onANewPhone({ languageChosen = true }) {
        go(EnrolDestination.TypeCode)
        opensLink("https://survey.example.org/")
        at<JoinHolder>()
        assertFalse(joining.offered)
    }

    @Test
    fun `a link for somebody who is working waits in front of the work until it is decided`() = onANewPhone {
        joins(below.link("Asim Pahar"))
        at<FirstFormsHolder>().goToForms()
        assertNull(screen)
        told.clear()

        opensLink(below.link("Bela Nodi"))
        at<JoinCheckHolder>().stop()
        at<JoinHolder>().back()
        assertNull(screen)
        assertNull(joining.link.value)
        // It was their own work all the time, so nothing begins anew.
        assertEquals(emptyList<String>(), told)
        assertEquals("Asim Pahar", now.person?.name)

        opensLink(below.link("Bela Nodi"))
        at<JoinCheckHolder>().join()
        choosesPin(Shell.OTHER_PIN)
        at<FirstFormsHolder>().goToForms()
        assertEquals("Bela Nodi", now.person?.name)
        assertEquals(person, now.person?.id)
        assertEquals(2, now.people.size)
    }

    @Test
    fun `a link at the locked app shows its server, and then the lock again`() = onANewPhone {
        joins()
        openAgain()
        at<UnlockHolder>()
        opensLink(below.link())
        at<JoinCheckHolder>().stop()
        at<JoinHolder>().back()
        at<UnlockHolder>()
        unlocks()
        assertNull(screen)
    }
}
