// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.sync.loseAnswer
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.sync.times
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment

/**
 * From the first start to a record that the office has accepted, as a new collector goes this way: in both languages,
 * in the dark, and on a small phone with the largest text. Every station is looked at and leaves a picture.
 */
internal class FirstDayTest : WholeApp() {
    private var look = ""
    private var station = 0

    private fun station(name: String) {
        lookFor(name)
        shoot("$look-%02d-$name".format(++station))
    }

    @Test
    fun `the first day in Bangla`() = firstDay("bn", Language.BANGLA)

    @Test
    fun `the first day in English`() = firstDay("en", Language.ENGLISH)

    @Test
    fun `the first day in the dark`() {
        app.look.choose(Appearance(dark = true))
        firstDay("dark", Language.BANGLA)
    }

    @Test
    fun `the first day on a small phone with large text`() {
        RuntimeEnvironment.setQualifiers("w320dp-h640dp-xhdpi")
        RuntimeEnvironment.setFontScale(2f)
        firstDay("large", Language.BANGLA)
    }

    private fun firstDay(look: String, language: Language) {
        this.look = look
        publishWaterPoints()
        val link = app.below.link("Rahima Khatun")
        open()
        joins(link, language)
        val network = app.below.phone.network.facts
        network.value = network.value.copy(offline = true)
        app.below.line = noNetwork
        fillsIn()
        findsItInTheOutbox()
        app.below.direct()
        app.below.between(times(3, loseAnswer))
        network.value = network.value.copy(offline = false)
        arrivesOverABadLine()
        corrects()
        isAccepted()
        allCanUseIt()
    }

    private fun joins(link: String, language: Language) {
        hand.run {
            sees("Choose a language")
            station("language")
            press(if (language == Language.BANGLA) "বাংলা" else "English")
        }
        afterChoosing(language)
        arrivesAt(Place.Joining(EnrolDestination.Join))
        station("join")
        hand.run {
            press(R.string.collect_join_by_hand)
            sees(R.string.collect_join_type_intro)
            type(link)
            station("type")
            press(R.string.common_continue)
            sees(R.string.collect_join_found)
            station("check")
            press(R.string.collect_join_now)
            sees(R.string.collect_welcome, "name" to "Rahima Khatun")
            station("why-a-pin")
        }
        choosesPin()
        hand.run {
            sees(R.string.android_first_ready)
            station("first-forms")
            press(R.string.collect_to_forms)
        }
        arrivesAt(Main.FORMS)
    }

    private fun fillsIn() = hand.run {
        sees(WaterPoint.title)
        station("forms")
        pressRow(word(WaterPoint.title))
        sees(WaterPoint.name)
        station("question-text")
        answer(WaterPoint.name, NAME)
        sees(WaterPoint.works)
        press(WaterPoint.yes)
        station("question-choice")
        next(WaterPoint.works)
        answer(WaterPoint.depth, digits("12"))
        sees(WaterPoint.visited)
        station("question-date")
        answer(WaterPoint.visited, digits("24/12/2026"))
        sees(WaterPoint.photo)
        press(R.string.fill_photo_take)
        press("Click")
        sees(R.string.fill_photo_remove)
        station("question-photo")
        next(WaterPoint.photo)
        sees(R.string.fill_end)
        station("end")
        finish(R.string.fill_finalise, R.string.collect_finished)
        sees(R.string.collect_finished_offline)
        station("finished")
        press(R.string.collect_to_forms)
        arrivesAt(Main.FORMS)
    }

    private fun findsItInTheOutbox() = hand.run {
        press(R.string.collect_outbox)
        arrivesAt(Main.OUTBOX)
        sees(NAME)
        sees(R.string.collect_state_offline)
        station("outbox-offline")
    }

    private fun arrivesOverABadLine() {
        hand.misses(R.string.collect_state_offline)
        station("outbox-bad-line")
        // The answers to all three questions with which the app tries the line were lost: it asks again after five
        // minutes.
        val before = app.below.phone.now()
        while (server.packages.stored.isEmpty()) passes(5.seconds)
        val took = (app.below.phone.now() - before).milliseconds
        assertTrue("it took $took", took < 6.minutes)
        hand.misses(R.string.collect_state_waiting)
        hand.sees(R.string.collect_state_sent)
        assertEquals("it arrives once, however often it is sent", 1, server.packages.stored.size)
        station("outbox-sent")
    }

    private fun corrects() {
        val record = server.packages.stored.single()
        server.review(record, "has_issues", """{"note":"$NOTE","may_edit":true}""")
        looksForNews()
        hand.run {
            press(R.string.collect_forms)
            sees(R.string.collect_to_correct)
            station("forms-asked")
            pressRow(NAME)
            sees(R.string.collect_office_asks)
            sees(NOTE)
            station("record-asked")
            press(R.string.collect_correct)
            sees(WaterPoint.name)
            sees(NOTE)
            station("correction")
            next(WaterPoint.name)
            sees(WaterPoint.works)
            next(WaterPoint.works)
            answer(WaterPoint.depth, "15")
            next(WaterPoint.visited)
            sees(R.string.fill_photo_remove)
            next(WaterPoint.photo)
            sees(NOTE)
            station("correction-end")
            finish(R.string.fill_save_correction, R.string.collect_finished_correction)
            station("correction-finished")
            press(R.string.common_close)
            sees(R.string.collect_corrected)
            station("record-corrected")
        }
        hand.until("the correction has arrived as well") { server.packages.stored.size == 2 }
        assertEquals(record, server.packages.records.getValue(server.packages.stored.last()).replaces)
    }

    private fun isAccepted() {
        server.review(server.packages.stored.last(), "approved")
        hand.run {
            press(R.string.collect_correction_see)
            sees(R.string.collect_kind_correction)
            goBack()
            goBack()
            arrivesAt(Main.FORMS)
            looksForNews()
            misses(R.string.collect_to_correct)
            press(R.string.collect_outbox)
            pressRow(word(R.string.collect_review_approved))
            sees(R.string.collect_kind_correction)
            sees(R.string.collect_review_approved)
            station("record-accepted")
            press(R.string.collect_answers)
            sees(word(WaterPoint.title))
            sees(digits("15"))
            station("answers")
        }
    }

    /** The person does not wait for the app to look by itself. */
    private fun looksForNews() = hand.run {
        press(R.string.collect_sync_more)
        sees(R.string.collect_sync_title)
        station("sending")
        press(R.string.android_sync_look)
        app.later(5.seconds)
        press(R.string.common_close)
        misses(R.string.android_sync_look)
    }

    private companion object {
        const val NAME = "Three Palms"
        const val NOTE = "Is the depth right?"
    }
}
