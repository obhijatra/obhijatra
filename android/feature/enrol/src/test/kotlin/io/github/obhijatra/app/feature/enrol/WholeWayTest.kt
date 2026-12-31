// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.sync.first
import io.github.obhijatra.app.sync.device.sync.loseAnswer
import io.github.obhijatra.app.sync.device.sync.times
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** From the first start to the first form, over a line that breaks at any place. */
class WholeWayTest {
    private suspend fun Shell.goesTheWholeWay(isTyped: Boolean) {
        server.addForm("form-1")
        val code = server.newCode(name = "Asim Pahar")
        at<LanguageHolder>().choose(Language.ENGLISH)
        if (isTyped) {
            at<JoinHolder>().type()
            joining.address.setTextAndPlaceCursorAtEnd("survey.example.org")
            joining.code.setTextAndPlaceCursorAtEnd(code)
            at<JoinTypeHolder>().goOn()
        } else {
            at<JoinHolder>().scan()
            at<ScanHolder>().read(server.link(code))
        }
        val check = at<JoinCheckHolder>()
        if (check.state.value.stage is JoinStage.Unanswered) {
            below.direct()
            check.askAgain()
        }
        val found = at<JoinCheckHolder>().state.value.stage as JoinStage.Found
        assertEquals(isTyped, found.fingerprint != null)
        check.join()
        quiet()
        if (screen == EnrolDestination.CheckServer) {
            assertEquals("no_connection", (check.state.value.stage as JoinStage.Found).problem)
            below.direct()
            check.join()
        }
        choosesPin()
        pass(20_000)
        below.direct()
        at<FirstFormsHolder>().lookNow()
        pass(20_000)
        val forms = at<FirstFormsHolder>().state.value
        assertEquals(listOf("Household visit" to true), forms.forms?.map { it.name to it.ready })
        assertNull(forms.problem)
        at<FirstFormsHolder>().goToForms()
        assertNull(screen)
        assertEquals("Asim Pahar", now.person?.name)
        assertEquals("one phone, whatever was asked twice", 1, server.devices.size)
        assertNull(joining.link.value)
    }

    @Test
    fun `with a scanned code`() = onANewPhone { goesTheWholeWay(isTyped = false) }

    @Test
    fun `with a typed code`() = onANewPhone { goesTheWholeWay(isTyped = true) }

    @Test
    fun `with a line that is cut after any number of requests`() {
        var asked = 0
        onANewPhone {
            goesTheWholeWay(isTyped = false)
            asked = server.log.size
        }
        assertTrue("$asked requests", asked > 5)
        for (n in 0..asked) {
            onANewPhone {
                below.between(first(n))
                goesTheWholeWay(isTyped = n % 2 == 0)
            }
        }
    }

    @Test
    fun `with an answer that is lost after any number of requests`() {
        for (n in 0..8) {
            onANewPhone {
                // The server does its work, and the phone does not hear of it.
                below.between { next ->
                    val losing = times(1, loseAnswer)(next)
                    times(n) { next }(losing)
                }
                goesTheWholeWay(isTyped = n % 2 == 0)
            }
        }
    }
}
