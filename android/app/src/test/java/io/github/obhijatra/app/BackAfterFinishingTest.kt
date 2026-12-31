// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.reasonWords
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.sync.noNetwork
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Somebody finishes a record, puts the phone away and comes back later. What they read first is about the record that
 * they have just completed: it must not look as if something had gone wrong with it.
 */
internal class BackAfterFinishingTest : WholeApp() {
    /** The last page of a form about a place that does not work, which has the fewest questions. */
    private fun finishes(name: String = "Three Palms") {
        beginsARecord(name)
        hand.choose(WaterPoint.works, WaterPoint.no)
        fillsInTheRest()
    }

    private fun isStillFinished(picture: String, heading: Int = R.string.collect_finished) {
        hand.sees(heading)
        hand.sees("Three Palms")
        hand.misses(R.string.collect_fill_failed)
        lookFor(picture)
        shoot(picture)
        allCanUseIt()
    }

    private fun offline() {
        app.below.line = noNetwork
    }

    @Test
    fun `after the app has locked by itself the record is finished, and another one can be begun`() {
        works()
        offline()
        finishes()
        passes(16.minutes)
        unlocks()
        isStillFinished("locked")
        hand.press(R.string.collect_fill_another)
        hand.answer(WaterPoint.name, "Old Bridge")
        hand.choose(WaterPoint.works, WaterPoint.no)
        fillsInTheRest()
        lock()
        unlocks()
        hand.sees("Old Bridge")
        hand.press(R.string.collect_to_forms)
        arrivesAt(Main.FORMS)
        hand.until("both records are kept") { session.now.value.working!!.state.value.unsent == 2 }
    }

    @Test
    fun `after Android has ended the app the record is finished, in Bangla too`() {
        works(language = Language.BANGLA)
        offline()
        finishes()
        val kept = endedByAndroid()
        open(saved = kept)
        unlocks()
        isStillFinished("ended")
        hand.goBack()
        arrivesAt(Main.FORMS)
    }

    @Test
    fun `the same for a draft that was opened from the list of drafts`() {
        works()
        offline()
        beginsARecord()
        hand.press(R.string.fill_save_and_close)
        arrivesAt(Main.FORMS)
        hand.press(R.string.collect_drafts)
        hand.pressRow("Three Palms")
        hand.choose(WaterPoint.works, WaterPoint.no)
        fillsInTheRest()
        lock()
        unlocks()
        isStillFinished("draft")
        hand.press(R.string.collect_fill_another)
        hand.sees(WaterPoint.name)
        hand.misses("Three Palms")
    }

    @Test
    fun `whatever has become of the record meanwhile is said`() {
        works()
        finishes()
        hand.until("the server has it") { server.packages.stored.size == 1 }
        exchange()
        lock()
        unlocks()
        isStillFinished("sent", R.string.collect_handed_in)

        hand.press(R.string.collect_fill_another)
        server.packages.reject = { "not_allowed" }
        hand.answer(WaterPoint.name, "Three Palms")
        hand.choose(WaterPoint.works, WaterPoint.no)
        fillsInTheRest()
        exchange()
        lock()
        unlocks()
        isStillFinished("refused", R.string.collect_state_attention)
        hand.sees(app.reasonWords("not_allowed", waiting = false))
        assertEquals(true, place is Place.Working)
    }
}
