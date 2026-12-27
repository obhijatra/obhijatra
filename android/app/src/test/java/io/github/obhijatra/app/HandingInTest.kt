// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.inAppLanguage
import io.github.obhijatra.app.core.strings.reasonWords
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.sync.noNetwork
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * The last day of somebody's work with a phone that has only mobile data: a form that waits for Wi-Fi, a record that
 * the server refuses at first, and leaving the server. At each step the screens say what is true and show a way on.
 */
internal class HandingInTest : WholeApp() {
    @Test
    fun `what waits, what is refused and how to leave is said truly, in English`() = theLastDay(Language.ENGLISH)

    @Test
    fun `the same in Bangla`() = theLastDay(Language.BANGLA)

    private fun theLastDay(language: Language) {
        val look = { name: String ->
            lookFor(name)
            shoot("$name-${if (language == Language.BANGLA) "bn" else "en"}")
        }
        works(language = language)
        aFormWaitsForWifi(look)
        aRecordIsFinished(look)
        theServerRefusesIt(look)
        thePersonLeaves(look)
        allCanUseIt()
    }

    private fun aFormWaitsForWifi(look: (String) -> Unit) {
        app.below.phone.network.facts.value = NetworkFacts(offline = false, metered = true, id = "mobile")
        server.describe("""{"media_network":"wifi"}""")
        val film = server.addFile(ByteArray(3_000_000) { (it % 251).toByte() }).toString().removePrefix("{")
        val change = """{"name":"With a film","attachments":[{"name":"how.mp4","type":"video/mp4",$film]}"""
        server.addForm("film", change, WaterPoint.xform)
        exchange()
        hand.sees(R.string.collect_state_wifi)
        look("forms-waiting")
        hand.press(R.string.collect_sync_more)
        hand.sees(R.string.android_forms_wifi_text)
        look("sheet-waiting")
        hand.press(R.string.common_close)
        hand.misses(R.string.android_forms_wifi_text)
        hand.pressRow("With a film")
        hand.sees(R.string.android_form_wifi_text, "size" to app.inAppLanguage().formats.bytes(3_000_000))
        look("form-waiting")
        hand.press(R.string.android_mobile_fetch)
        hand.sees(WaterPoint.name)
        hand.goBack()
        arrivesAt(Main.FORMS)
        hand.misses(R.string.collect_state_wifi)
        hand.sees(R.string.collect_line_sent)
    }

    private fun aRecordIsFinished(look: (String) -> Unit) {
        app.below.line = noNetwork
        beginsARecord()
        hand.choose(WaterPoint.works, WaterPoint.no)
        fillsInTheRest()
        look("finished")
        passes(16.minutes)
        unlocks()
        hand.sees(R.string.collect_finished)
        look("finished-again")
        hand.press(R.string.collect_to_forms)
        arrivesAt(Main.FORMS)
    }

    private fun theServerRefusesIt(look: (String) -> Unit) {
        server.packages.reject = { "bad_content" }
        app.below.direct()
        exchange()
        hand.sees(R.string.collect_line_attention, "n" to 1)
        hand.press(R.string.collect_sync_more)
        hand.press(R.string.android_sync_look)
        settle()
        hand.misses(R.string.collect_sync_done)
        look("sheet-refused")
        hand.press(R.string.common_close)
    }

    private fun thePersonLeaves(look: (String) -> Unit) {
        goTo(WorkPlace.Leave)
        hand.sees(R.string.collect_leave_unsent, "n" to 1)
        look("leave-refused")
        hand.press(R.string.collect_handed_in_back)
        arrivesAt(Main.OUTBOX)
        look("outbox-refused")
        hand.pressRow("Three Palms")
        hand.sees(app.inAppLanguage().reasonWords("bad_content", waiting = false))
        look("record-refused")
        server.packages.reject = { null }
        hand.press(R.string.collect_send_again)
        hand.until("the server has it") { server.packages.records.size == 1 }
        goTo(WorkPlace.Leave)
        hand.misses(R.string.collect_line_attention, "n" to 1)
        look("leave")
        hand.press(R.string.collect_leave_yes)
        hand.sees(R.string.collect_leave_ask, "name" to "Rahima Khatun")
        look("leave-ask")
        hand.confirm(R.string.collect_leave_yes)
        hand.until("nobody works here any more") { session.now.value.people.isEmpty() }
        assertEquals(1, server.packages.records.size)
        hand.until("somebody can join") { place is Place.Joining }
        look("left")
    }
}
