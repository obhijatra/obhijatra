// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.sync.noNetwork
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The place where a record was finished, shown again after the app was locked or ended. */
internal class FinishedTest : FillTest() {
    private fun Shown.finished() = again().arrive().stage as FillStage.Finished

    /** The copies here are looked through when the app starts, and once an hour. */
    private fun clearsAway() {
        startAgain()
        sync()
        assertTrue(finished().isEmpty())
    }

    @Test
    fun `a correction is finished as well, and the way leads back to the record`() {
        join(publish())
        val old = sendOne()
        review(old, "Is it really 12 metres deep?")
        app.line = noNetwork
        val place = Shown(Task.Correct(finished().single().summary.id)).arrive()
        place.onScreen {
            pass("Name of the place")
            pass("Does it work?")
            answer("How deep is it?", "21")
            pass("A photo of the well")
            finishCorrection()
        }
        val now = place.finished()
        assertTrue(now.isCorrection)
        assertEquals("Three Palms", now.record?.title)
        place.onScreen {
            sees(R.string.collect_finished_correction)
            misses(R.string.collect_fill_another)
            shoot("finished-correction")
            press(R.string.common_close)
        }
        assertEquals("back", place.led.last())
    }

    @Test
    fun `a record of which the form keeps no copy has been sent, wherever it was opened`() {
        join(publish(change = """{"settings":{"auto_send":true,"keep_sent_days":0,"allow_edit_sent":true}}"""))
        val begun = Shown(Task.New("form-1"), "begun").arrive()
        begun.onScreen { answer("Name of the place", "Three Palms") }
        until("Saving") { isKept("Three Palms", at = "works") }
        begun.close()
        for ((mark, task) in listOf("draft" to Task.Draft(drafts().single().summary.id), "new" to Task.New("form-1"))) {
            val place = Shown(task, mark).arrive()
            place.onScreen {
                fillIn()
                finish()
            }
            sync()
            clearsAway()
            assertNull(place.finished().record)
            place.onScreen {
                sees(R.string.collect_handed_in)
                sees(R.string.collect_handed_in_text)
                misses("Three Palms")
                shoot("handed-in")
                press(R.string.collect_fill_another)
                sees("Name of the place")
                misses("Three Palms")
            }
            // Whoever has begun the next one finds that, and not the one before.
            place.onScreen { answer("Name of the place", "Old Bridge") }
            until("Saving") { isKept("Old Bridge", at = "works") }
            place.again().arrive().onScreen { sees("Does it work?") }
            val left = drafts().single().summary.id
            wait { vault.records.discard(left) }
            place.close()
        }
        assertEquals(2, app.server.packages.stored.size)
    }

    @Test
    fun `a disk that is full right after the end changes nothing about it`() {
        join(publish())
        app.line = noNetwork
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            fillIn()
            until("The end as the place") { Place.of(drafts().single().answers.place).at == null }
            // The sealed photo, the sealed answers, and the record itself fit.
            strike(4, PhoneFault.Code.STORAGE_FULL)
            finish()
        }
        assertTrue(hasStruck)
        relieve()
        assertEquals("Three Palms", place.finished().record?.title)
    }
}
