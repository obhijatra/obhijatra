// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import io.github.obhijatra.app.core.designsystem.testing.assertNotKept
import io.github.obhijatra.app.core.designsystem.testing.everythingIn
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Test

/** What happens to somebody who is filling in a form. Nothing that they have entered may get lost. */
internal class MiddleOfAFormTest : WholeApp() {
    @Test
    fun `turning the phone changes nothing`() {
        works()
        beginsARecord()
        hand.choose(WaterPoint.works, WaterPoint.yes)
        hand.sees(WaterPoint.depth)
        hand.type("1")
        turn("w800dp-h360dp-land-xhdpi")
        hand.sees(WaterPoint.depth)
        hand.sees("1")
        shoot("turned")
        hand.answer(WaterPoint.depth, "12")
        turn("w360dp-h800dp-port-xhdpi")
        fillsInTheRest()
        assertEquals("nothing was begun twice", 1, records())
    }

    @Test
    fun `after Android has ended the app the person goes on where they were`() {
        works()
        beginsARecord()
        hand.choose(WaterPoint.works, WaterPoint.yes)
        hand.sees(WaterPoint.depth)
        hand.type("12")
        val kept = endedByAndroid()
        open(saved = kept)
        unlocks()
        hand.sees(WaterPoint.depth)
        hand.sees("12")
        hand.next(WaterPoint.depth)
        fillsInTheRest()
        assertEquals("nothing was begun twice", 1, records())
    }

    @Test
    fun `Android is given no part of an answer to keep`() {
        works()
        beginsARecord("Three Palms")
        hand.choose(WaterPoint.works, WaterPoint.no)
        hand.sees(WaterPoint.visited)
        hand.type("03/04/1987")
        hand.press(R.string.common_date_choose)
        hand.sees("April 1987")
        // Turning the phone changes nothing: this much stays in the app's own memory.
        hand.press(R.string.common_month_previous)
        turn("w800dp-h360dp-land-xhdpi")
        hand.sees("March 1987")
        val kept = endedByAndroid()
        assertNotKept(everythingIn(kept), "Three Palms", "1987", 1987)
        // Which sheet was open may be kept. What it shows comes from the store again.
        open(saved = kept)
        unlocks()
        hand.sees("April 1987")
    }

    @Test
    fun `after the app has died the record is among the drafts`() {
        works()
        beginsARecord()
        endedByAndroid()
        open()
        unlocks()
        arrivesAt(Main.FORMS)
        hand.sees(R.string.collect_go_on)
        hand.pressRow("Three Palms")
        hand.sees(WaterPoint.works)
    }

    @Test
    fun `the lock keeps what is half entered`() {
        works()
        beginsARecord()
        hand.choose(WaterPoint.works, WaterPoint.yes)
        hand.sees(WaterPoint.depth)
        hand.type("12")
        lock()
        hand.misses("12")
        unlocks()
        hand.sees(WaterPoint.depth)
        hand.sees("12")
    }

    @Test
    fun `a phone that has much to do stores the answer before it locks`() {
        works()
        beginsARecord()
        // For two seconds nothing gets its turn that is not done on the main thread or on the disk.
        repeat(maxOf(2, Runtime.getRuntime().availableProcessors())) {
            CoroutineScope(Dispatchers.Default).launch { Thread.sleep(2000) }
        }
        passes(16.minutes)
        unlocks()
        hand.sees(WaterPoint.works)
    }

    @Test
    fun `the app locks by itself, and at once when somebody comes back late`() {
        works()
        beginsARecord()
        passes(16.minutes)
        hand.until("it is locked") { place == Place.Lock }
        unlocks()
        hand.sees(WaterPoint.works)
        away { app.below.phone.sleep(16.minutes.inWholeMilliseconds) }
        hand.until("it is locked") { place == Place.Lock }
        unlocks()
        hand.sees(WaterPoint.works)
    }

    @Test
    fun `whoever leaves a form finds it among the drafts`() {
        works()
        beginsARecord()
        hand.press(R.string.fill_save_and_close)
        arrivesAt(Main.FORMS)
        hand.press(R.string.collect_drafts)
        hand.pressRow("Three Palms")
        hand.sees(WaterPoint.works)
        hand.goBack()
        hand.sees(WaterPoint.name)
        hand.goBack()
        hand.press(R.string.fill_save_draft)
        arrivesAt(Main.DRAFTS)
    }

    private fun records() = app.run {
        session.now.value.working!!.vault.records.list(*RecordSummary.State.entries.toTypedArray()).size
    }
}
