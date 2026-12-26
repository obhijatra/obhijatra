// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.io.InputStream
import java.time.Duration
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment

/** A full phone, a lock at the wrong moment, and an office that changes its mind. */
internal class TroubleTest : FillTest() {
    private val photoBytes = Photo(0).bytes

    private val full get() = RuntimeEnvironment.getApplication().errorWords("storage_full", false)

    /** Everything was answered, and a hidden answer is kept as well. */
    private fun Hand.fillInWithHidden() {
        fillIn()
        goBackFrom(word(R.string.fill_end))
        goBackFrom("A photo of the well")
        goBackFrom("How deep is it?")
        choose("Does it work?", "No")
        pass("A photo of the well")
        sees(R.string.fill_end)
        until("Saving") { drafts().single().answers.let { "no</works>" in it.xml && Place.of(it.place).at == null } }
    }

    private fun arrivesOnce() {
        sync()
        assertTrue(drafts().isEmpty())
        assertEquals(1, app.server.packages.stored.size)
        assertArrayEquals(photoBytes, app.server.packages.records.values.single().files.single().bytes)
    }

    @Test
    fun `a photo that finds no room waits until there is some`() {
        join(publish())
        Shown(Task.New("form-1")).arrive().onScreen {
            answer("Name of the place", "Three Palms")
            choose("Does it work?", "Yes")
            answer("How deep is it?", "12")
            until("Saving") { isKept("<depth>12</depth>", at = "photo") }
            strike(1, PhoneFault.Code.STORAGE_FULL)
            press(R.string.fill_photo_take)
            press("Click")
            sees(R.string.android_form_file_waits, "question" to "A photo of the well")
            sees(full)
            shoot("no-room")
            press(R.string.common_try_again)
            until("The end of trying") { !shows(R.string.common_working) }
            sees(R.string.android_form_file_waits, "question" to "A photo of the well")
            relieve()
            press(R.string.common_try_again)
            sees(R.string.fill_photo_remove)
            pass("A photo of the well")
            finish()
        }
        arrivesOnce()
    }

    @Test
    fun `a full disk at any step of a photo is said, and the photo is there when the app ends after that`() {
        var step = 0
        do {
            if (step > 0) {
                end()
                begin()
            }
            join(publish())
            val place = Shown(Task.New("form-1")).arrive()
            var isFull = false
            place.onScreen {
                answer("Name of the place", "Three Palms")
                choose("Does it work?", "Yes")
                answer("How deep is it?", "12")
                until("Saving") { isKept("<depth>12</depth>", at = "photo") }
                strike(++step, PhoneFault.Code.STORAGE_FULL)
                press(R.string.fill_photo_take)
                press("Click")
                until("An answer") { shows(full) || ".png</photo>" in drafts().single().answers.xml }
                isFull = shows(full)
                assertEquals("step $step", hasStruck, isFull)
                val isWaiting = shows(word(R.string.android_form_file_waits, "question" to "A photo of the well"))
                relieve()
                if (isWaiting) press(R.string.common_try_again)
                sees(R.string.fill_photo_remove)
            }
            // Nobody saves anything any more.
            startAgain()
            place.again().arrive().onScreen {
                sees("A photo of the well")
                sees(R.string.fill_photo_remove)
                pass("A photo of the well")
                finish()
            }
            arrivesOnce()
            place.close()
        } while (isFull)
        assertTrue("There were only $step steps", step > 3)
    }

    @Test
    fun `a full disk at any step of finishing costs nothing`() {
        var step = 0
        var isFull = true
        while (isFull) {
            if (step > 0) {
                end()
                begin()
            }
            join(publish())
            val place = Shown(Task.New("form-1")).arrive()
            place.onScreen {
                fillInWithHidden()
                strike(++step, PhoneFault.Code.STORAGE_FULL)
                press(R.string.fill_finalise)
                until("An answer") { hasStruck || shows(R.string.collect_finished) }
                isFull = hasStruck
                // The last steps come after the sealing: the record is on its way, whatever room there is.
                until("An answer") { shows(full) || shows(R.string.collect_finished) }
            }
            relieve()
            if (place.stage is FillStage.Open && drafts().isNotEmpty()) {
                // The person changes something before trying again, and then the app ends.
                place.onScreen {
                    goBackFrom(word(R.string.fill_end))
                    goBackFrom("A photo of the well")
                    goBackFrom("Does it work?")
                    answer("Name of the place", "Four Palms")
                    until("Saving") { isKept("<name>Four Palms</name>", at = "works") }
                }
                startAgain()
                place.again().arrive()
                val kept = drafts().single().answers.xml
                assertTrue("$step: $kept", "<name>Four Palms</name>" in kept && "<depth>12</depth>" in kept)
                place.onScreen {
                    fillIn()
                    finish()
                }
            }
            arrivesOnce()
            place.close()
        }
        assertTrue("There were only $step steps", step > 4)
    }

    @Test
    fun `a lock in the middle of a photo waits for it`() {
        join(publish())
        val place = Shown(Task.New("form-1")).arrive()
        photo = LockingPhoto { app.session.lock() }
        place.onScreen {
            answer("Name of the place", "Three Palms")
            choose("Does it work?", "Yes")
            answer("How deep is it?", "12")
            press(R.string.fill_photo_take)
            press("Click")
            until("The lock") { !vault.unlocked.value }
        }
        place.close()
        unlock()
        place.again().arrive().onScreen {
            sees("A photo of the well")
            sees(R.string.fill_photo_remove)
            pass("A photo of the well")
            finish()
        }
        arrivesOnce()
    }

    @Test
    fun `a lock in the middle of finishing leaves a whole draft or a finished record`() {
        for (step in 1..6) {
            if (step > 1) {
                end()
                begin()
            }
            join(publish())
            val place = Shown(Task.New("form-1")).arrive()
            place.onScreen {
                fillInWithHidden()
                meanwhile(step) { app.session.lock() }
                press(R.string.fill_finalise)
                until("The lock") { !vault.unlocked.value }
            }
            relieve()
            place.close()
            unlock()
            place.again().arrive()
            if (place.stage is FillStage.Open) {
                assertTrue("step $step", "<depth>12</depth>" in drafts().single().answers.xml)
                place.onScreen { finish() }
            }
            arrivesOnce()
            place.close()
        }
    }

    @Test
    fun `whoever locks a form that is just opening sees nothing of it`() {
        join(publish())
        val place = Shown(Task.New("form-1"))
        wait { app.session.lock() }
        later(1_000)
        assertEquals(FillStage.Opening, place.stage)
        place.close()
        unlock()
        assertTrue(place.again().arrive().stage is FillStage.Open)
    }

    @Test
    fun `the office closes the form and brings a new version, and what was begun goes on`() {
        join(publish())
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            answer("Name of the place", "Three Palms")
            until("Saving") { drafts().size == 1 }
            publish(change = """{"state":"closing","version_id":"form-1-v2"}""")()
            sync()
            fillIn()
            finish()
            // There cannot be another one, and the page says why.
            press(R.string.collect_fill_another)
            sees(RuntimeEnvironment.getApplication().errorWords("form_closed", false))
        }
        arrivesOnce()
    }

    /** The form is open and nothing is answered yet when the office changes this. The record is kept, and sent. */
    private fun keepsWhatWasBegun(change: () -> Unit) {
        join(publish())
        Shown(Task.New("form-1")).arrive().onScreen {
            sees("Name of the place")
            change()
            // What came with the first is downloaded, and what nobody needs any more goes with the second.
            repeat(2) { sync() }
            answer("Name of the place", "Three Palms")
            until("Saving") { drafts().size == 1 }
            fillIn()
            finish()
        }
        arrivesOnce()
    }

    @Test
    fun `the office closes the form just before the first answer, and the record is kept`() =
        keepsWhatWasBegun(publish(change = """{"state":"closing"}"""))

    @Test
    fun `the office takes the form away just before the first answer, and the record is kept`() =
        keepsWhatWasBegun { app.server.delete("form", "form-1") }

    @Test
    fun `the office wants a newer app just before the first answer, and the record is kept`() =
        keepsWhatWasBegun { app.server.describe("""{"min_app":"0.2.0"}""") }

    @Test
    fun `a new version arrives just before the first answer, and the record is kept`() =
        keepsWhatWasBegun(publish(change = """{"version_id":"form-1-v2"}""", xform = Forms.plain()))

    @Test
    fun `the time of a record comes while somebody is about to correct it`() {
        join(publish(change = """{"settings":{"auto_send":true,"keep_sent_days":2,"allow_edit_sent":true}}"""))
        sendOne()
        val old = finished().single().summary
        wait { vault.lock() }
        app.phone.setClock(Duration.ofDays(2).minusMinutes(30).toMillis())
        unlock()
        Shown(Task.Correct(old.id)).arrive().onScreen {
            sees("Three Palms")
            // The phone looks for copies to delete once an hour. All that time the person is at it.
            repeat(6) {
                app.phone.sleep(Duration.ofMinutes(10).toMillis())
                engine.used()
            }
            sync()
            answer("Name of the place", "Four Palms")
            until("Saving") { drafts().size == 1 }
        }
        assertEquals(old.instance, drafts().single().summary.replaces)
    }

    /** While somebody reads it, something else begins. */
    private class LockingPhoto(private val begin: suspend () -> Unit) : CapturedFile {
        override val name = null
        override val type = "image/png"
        override val size = null

        override fun open(): InputStream {
            CoroutineScope(Dispatchers.Main).launch { begin() }
            // So that it has begun before the first piece is there.
            Thread.sleep(100)
            return Photo(0).bytes.inputStream()
        }
    }
}
