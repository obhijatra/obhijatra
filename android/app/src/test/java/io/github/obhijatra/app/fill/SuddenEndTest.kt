// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.OpenRecord
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The app ends without any warning: once just before each single thing that it stores, which is once between every
 * two steps. Then the person opens it again and goes on.
 */
internal class SuddenEndTest : FillTest() {
    /** Parts of the answers that must be stored by now. */
    private val safe = mutableListOf<String>()

    /** The picture that must be at its question by now, or a newer one. */
    private var safePhoto: Photo? = null
    private val photos = List(3, ::Photo)

    /**
     * Does all of it with a new phone and a new server; the app dies one step later each time, until it has lived
     * through everything.
     *
     * @param live gives the place where the person was.
     */
    private fun atEveryStep(atLeast: Int, prepare: () -> Unit = {}, live: (step: Int) -> Shown, then: (Shown) -> Unit) {
        var step = 0
        do {
            if (step > 0) {
                end()
                begin()
            }
            safe.clear()
            safePhoto = null
            join(publish())
            prepare()
            val place = live(++step)
            val hasDied = isDead
            try {
                startAgain()
                // Whatever has reached the store may not get lost any more, even if no answer names it yet.
                drafts().forEach { draft ->
                    val stored = filesOf(draft).values
                    safePhoto = photos.lastOrNull { stored.has(it) } ?: safePhoto
                }
                then(place.again().arrive())
            } catch (e: Throwable) {
                throw AssertionError("The app died at step $step.", e)
            }
            place.close()
        } while (hasDied)
        assertTrue("There were only $step steps.", step > atLeast)
    }

    /** Once these answers are stored they may not get lost any more, and they must be stored soon. */
    private fun isSafe(vararg answers: String) {
        untilStored { draft -> answers.all { it in draft.answers.xml } }
        if (!isDead) safe += answers
    }

    private fun isSafe(photo: Photo) {
        untilStored { photo.isAnswerOf(it) }
        if (!isDead) safePhoto = photo
    }

    private fun untilStored(isThere: (OpenRecord) -> Boolean) = until("Saving") {
        try {
            isDead || drafts().any(isThere)
        } catch (_: DeviceError) {
            isDead
        }
    }

    private fun Collection<ByteArray>.has(photo: Photo) = any(photo.bytes::contentEquals)

    private fun Photo.isAnswerOf(record: OpenRecord): Boolean {
        val name = PHOTO.find(record.answers.xml)?.groupValues?.get(1).orEmpty()
        return bytes.contentEquals(filesOf(record)[name])
    }

    /** Whether everything is there which must be. */
    private fun check(record: OpenRecord) {
        safe.forEach { assertTrue("$it is lost", it in record.answers.xml) }
        safePhoto?.let { assertTrue("The photo is lost", it.isAnswerOf(record)) }
    }

    /** The person opens the app again, sees everything, completes it and sends it. */
    private fun goOn(place: Shown, end: Hand.() -> Unit = Hand::finish) {
        if (place.stage == FillStage.Refused(Refusal.Told(DeviceError.Code.NOT_A_DRAFT))) {
            assertTrue(drafts().isEmpty())
        } else {
            // A photo that was stored just before the end comes to its question now.
            until("The photo") { drafts().all { safePhoto?.isAnswerOf(it) != false } }
            assertTrue(drafts().size <= 1)
            drafts().forEach(::check)
            if (drafts().isEmpty()) assertTrue("$safe and nothing is there", safe.isEmpty())
            place.onScreen {
                fillIn()
                end()
            }
            assertTrue(drafts().isEmpty())
        }
        check(finished().first())
        sync()
    }

    @Test
    fun `answers and photos`() = atEveryStep(
        atLeast = 12,
        live = { step ->
            Shown(Task.New("form-1")).arrive().apply {
                onScreen {
                    dieAt(step)
                    answer("Name of the place", "Three Palms")
                    isSafe("<name>Three Palms</name>")
                    choose("Does it work?", "Yes")
                    isSafe("<works>yes</works>")
                    answer("How deep is it?", "12")
                    isSafe("<depth>12</depth>")
                    photo = photos[1]
                    takePhoto()
                    isSafe(photos[1])
                    photo = photos[2]
                    press(R.string.fill_photo_again)
                    press("Click")
                    isSafe(photos[2])
                }
            }
        }
    ) { place ->
        goOn(place)
        assertEquals(1, app.server.packages.stored.size)
        val received = app.server.packages.records.values.single()
        assertTrue("<name>Three Palms</name><works>yes</works><depth>12</depth>" in received.xml)
        assertEquals(1, received.files.size)
    }

    @Test
    fun `finishing, which leaves out what does not apply`() = atEveryStep(
        // The sealed photo, the sealed answers, and the moment in which the draft becomes a finished record.
        atLeast = 3,
        live = { step ->
            Shown(Task.New("form-1")).arrive().apply {
                onScreen {
                    fillIn()
                    // The answer to the next question is kept while the question is hidden.
                    goBackFrom(word(R.string.fill_end))
                    goBackFrom("A photo of the well")
                    goBackFrom("How deep is it?")
                    choose("Does it work?", "No")
                    pass("A photo of the well")
                    sees(R.string.fill_end)
                    isSafe("<works>no</works>", "<depth>12</depth>")
                    isSafe(photos[0])
                    until("The end as the place") { Place.of(drafts().single().answers.place).at == null }
                    dieAt(step)
                    finish()
                }
            }
        }
    ) { place ->
        if (place.stage is FillStage.Open) {
            place.onScreen { sees(R.string.fill_end) }
        } else {
            // A finished record says nothing about it.
            safe -= "<depth>12</depth>"
        }
        drafts().forEach(::check)
        safe -= "<depth>12</depth>"
        goOn(place)
        assertEquals(1, app.server.packages.stored.size)
        val received = app.server.packages.records.values.single()
        assertTrue(received.xml, "<works>no</works>" in received.xml && "<depth>12" !in received.xml)
        assertTrue(received.files.map { it.bytes }.has(photos[0]))
    }

    /** Until a record is sealed it is a draft, with everything that a draft has. */
    @Test
    fun `finishing breaks off, and the draft moves to a new enrolment as it was`() {
        join(publish())
        Shown(Task.New("form-1")).arrive().onScreen {
            fillIn()
            goBackFrom(word(R.string.fill_end))
            goBackFrom("A photo of the well")
            goBackFrom("How deep is it?")
            choose("Does it work?", "No")
            pass("A photo of the well")
            until("The end as the place") { Place.of(drafts().single().answers.place).at == null }
            dieAt(3)
            press(R.string.fill_finalise)
            until("The end of the app") { isDead }
        }
        startAgain()
        val old = vault.person
        join()
        wait {
            app.device.openEarlier(old, GOOD_PIN)
            app.device.bringOver(old, vault.person)
        }
        val moved = drafts().single()
        assertTrue(moved.answers.xml, "<works>no</works><depth>12</depth>" in moved.answers.xml)
        Shown(Task.Draft(moved.summary.id), "moved").arrive().onScreen {
            goBackFrom(word(R.string.fill_end))
            goBackFrom("A photo of the well")
            choose("Does it work?", "Yes")
            sees("12")
        }
    }

    @Test
    fun `a correction with another photo`() {
        var old = ""
        atEveryStep(
            atLeast = 10,
            prepare = {
                old = sendOne()
                review(old, "Is it really 12 metres deep?")
            },
            live = { step ->
                Shown(Task.Correct(finished().single().summary.id)).arrive().apply {
                    onScreen {
                        dieAt(step)
                        pass("Name of the place")
                        pass("Does it work?")
                        answer("How deep is it?", "21")
                        isSafe("<depth>21</depth>")
                        isSafe(photos[0])
                        photo = photos[1]
                        press(R.string.fill_photo_again)
                        press("Click")
                        isSafe(photos[1])
                        pass("A photo of the well")
                        finishCorrection()
                    }
                }
            }
        ) { place ->
            // What was sent is untouched, whatever became of its correction.
            val sent = finished().first { it.summary.instance == old }
            assertTrue("<depth>12</depth>" in sent.answers.xml)
            assertTrue(filesOf(sent).values.has(photos[0]))
            goOn(place, Hand::finishCorrection)
            assertEquals(2, app.server.packages.stored.size)
            assertEquals(old, app.server.packages.records.values.last().replaces)
        }
    }

    private companion object {
        val PHOTO = Regex("<photo>([^<]*)</photo>")
    }
}
