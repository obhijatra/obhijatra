// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.graphics.BitmapFactory
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.office.Collector
import io.github.obhijatra.app.sync.device.office.Office
import io.github.obhijatra.app.sync.device.office.OfficeRecord
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull

private const val PERSON = "Rahima Khatun"

// The office has given its form a name in one language only, so it is the same in the app in Bangla.
private val TITLE = WaterPoint.title.english

/** What the office has done before anybody can go this path. */
class Prepared(val office: Office) {
    val form: String = office.form(TITLE, WaterPoint.xform)
    val collector: Collector = office.collector(PERSON)
}

/**
 * From a code to a record that the office has accepted, against the real server. The people at the office are played
 * by this class; the phone is an emulator, or the made-up one of the unit tests.
 *
 * @param takesPhoto what the person does once the camera is open.
 * @param station called wherever a picture is worth keeping.
 */
class FirstPath(
    private val hand: Fingers,
    private val prepared: Prepared,
    private val takesPhoto: Fingers.() -> Unit,
    private val station: (name: String) -> Unit
) {
    private val office = prepared.office

    /** On a phone on which nobody has worked yet. [afterChoosing] does what Android may do when the language changes. */
    fun joins(afterChoosing: () -> Unit = {}) = hand.run {
        sees("Choose a language")
        station("language")
        press("বাংলা")
        afterChoosing()
        press(R.string.collect_join_by_hand)
        sees(R.string.collect_join_type_intro)
        type(prepared.collector.link)
        press(R.string.common_continue)
        sees(R.string.collect_join_found)
        sees(Office.NAME)
        station("check")
        press(R.string.collect_join_now)
        sees(R.string.collect_welcome, "name" to PERSON)
        press(R.string.collect_pin_choose)
        sees(R.string.collect_pin_new)
        enter(GOOD_PIN)
        press(R.string.common_continue)
        sees(R.string.collect_pin_again)
        enter(GOOD_PIN)
        press(R.string.collect_pin_save)
        sees(R.string.android_first_ready)
        press(R.string.collect_to_forms)
        sees(TITLE)
        station("forms")
    }

    /** Somebody who has joined opens the app, which may have locked itself in the meantime. */
    fun comesBack() = hand.run {
        until("the app is open") { shows(R.string.collect_unlock) || shows(R.string.collect_outbox) }
        if (shows(R.string.collect_unlock)) {
            enter(GOOD_PIN)
            press(R.string.collect_unlock)
        }
        press(R.string.collect_forms)
        sees(TITLE)
    }

    fun sendsARecord() {
        hand.run {
            begins("Three Palms")
            press(WaterPoint.yes)
            station("question")
            next(WaterPoint.works)
            answer(WaterPoint.depth, digits("12"))
            answer(WaterPoint.visited, digits("24/12/2026"))
            next(WaterPoint.photo)
        }
        val record = arrives("Three Palms")
        assertEquals("Three Palms", record.title)
        assertAnswer("depth", "12", record)
        assertAnswer("visited", "2026-12-24", record)
    }

    /** The office asks for a correction and accepts it. */
    fun corrects() {
        val before = records().single { it.title == "Three Palms" }
        office.review(before, "has_issues", NOTE)
        hand.run {
            looksForNews()
            press(R.string.collect_forms)
            sees(R.string.collect_to_correct)
            pressRow("Three Palms")
            sees(NOTE)
            station("asked")
            press(R.string.collect_correct)
            sees(WaterPoint.name)
            next(WaterPoint.name)
            sees(WaterPoint.works)
            next(WaterPoint.works)
            answer(WaterPoint.depth, digits("15"))
            next(WaterPoint.visited)
            next(WaterPoint.photo)
            finish(R.string.fill_save_correction, R.string.collect_finished_correction)
            press(R.string.common_close)
            sees(R.string.collect_corrected)
        }
        var after = before
        // Asked only now and then: the server does not answer whoever asks all the time.
        hand.until("the correction has arrived") {
            Thread.sleep(500)
            after = records().single { it.id == before.id }
            after.revision > before.revision
        }
        assertAnswer("depth", "15", after)
        office.review(after, "approved")
        hand.run {
            press(R.string.common_back)
            looksForNews()
            misses(R.string.collect_to_correct)
            press(R.string.collect_outbox)
            sees(R.string.collect_review_approved)
            station("accepted")
        }
    }

    fun sendsAPhoto() {
        hand.run {
            begins("Old Bridge")
            choose(WaterPoint.works, WaterPoint.no)
            sees(WaterPoint.visited)
            next(WaterPoint.visited)
            press(R.string.fill_photo_take)
            takesPhoto()
            sees(R.string.fill_photo_remove)
            station("photo")
            next(WaterPoint.photo)
        }
        val record = arrives("Old Bridge")
        assertEquals(1, record.files)
        val name = checkNotNull(answers(record)["photo"]) { "no photo is named in the answers" }
        val photo = office.file(record, name)
        assertNotNull("$name is no picture", BitmapFactory.decodeByteArray(photo, 0, photo.size))
    }

    private fun Fingers.begins(place: String) {
        pressRow(TITLE)
        answer(WaterPoint.name, place)
        sees(WaterPoint.works)
    }

    /** Finishes the open form and gives the record as the office has it then, with all of its files. */
    private fun arrives(place: String): OfficeRecord {
        hand.run {
            finish(R.string.fill_finalise, R.string.collect_finished)
            press(R.string.collect_to_forms)
            press(R.string.collect_outbox)
            sees(place)
            misses(R.string.collect_state_waiting)
            sees(R.string.collect_state_sent)
            station("sent")
        }
        var record: OfficeRecord? = null
        hand.until("the office has all of \"$place\"") {
            Thread.sleep(500)
            record = records().find { it.title == place && it.filesMissing == 0L }
            record != null
        }
        return record!!
    }

    private fun Fingers.looksForNews() {
        press(R.string.collect_sync_more)
        press(R.string.android_sync_look)
        press(R.string.common_close)
        misses(R.string.android_sync_look)
    }

    private fun records() = office.records(prepared.form)

    private fun assertAnswer(question: String, expected: String, record: OfficeRecord) =
        assertEquals(question, expected, answers(record)[question])

    /** This form has no groups and no repeats, so its answers are simply the elements without others in them. */
    private fun answers(record: OfficeRecord): Map<String, String> =
        Regex("<([a-z]+)>([^<]+)</\\1>").findAll(office.content(record).decodeToString())
            .associate { it.groupValues[1] to it.groupValues[2] }

    private companion object {
        const val NOTE = "Is the depth right?"
    }
}
