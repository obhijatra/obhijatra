// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.json
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** From the first answer to the server. */
internal class FillingTest : FillTest() {
    private fun publish(id: String = "form-1", change: String = "{}", xform: String = Forms.well(id)): () -> Unit =
        { app.server.addForm(id, change, xform) }

    private fun Hand.takePhoto() {
        press(R.string.fill_photo_take)
        press("Click")
        sees(R.string.fill_photo_remove)
    }

    private fun Hand.fillIn(name: String) {
        answer("Name of the place", name)
        choose("Does it work?", "Yes")
        answer("How deep is it?", "12")
        sees("A photo of the well")
        takePhoto()
        next()
        sees(R.string.fill_end)
    }

    /** One record of the form is with the server. */
    private fun sendOne(name: String): String {
        Shown(Task.New("form-1"), "before").arrive().apply {
            onScreen {
                fillIn(name)
                press(R.string.fill_finalise)
                sees(R.string.collect_finished)
            }
            close()
        }
        sync()
        return app.server.packages.stored.last()
    }

    private fun review(instance: String, note: String) {
        app.server.review(instance, "has_issues", """{"note":"$note","may_edit":true}""")
        sync()
    }

    private val isLocked get() = !vault.unlocked.value

    @Test
    fun `a new record goes from the first answer to the server`() {
        join(publish())
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            fillIn("Three Palms")
            press(R.string.fill_finalise)
            sees(R.string.collect_finished)
            sees("Three Palms")
            sees(R.string.collect_finished_text)
            shoot("finished")
            press(R.string.collect_to_forms)
        }
        assertEquals(listOf("answers", "forms", "no answers"), place.led)
        sync()
        val received = app.server.packages.records.values.single()
        assertTrue("<name>Three Palms</name><works>yes</works><depth>12</depth>" in received.xml)
        assertArrayEquals(Photo.bytes, received.files.single().bytes)
        assertTrue(received.files.single().name in received.xml)
        assertTrue(drafts().isEmpty())
        assertEquals("Three Palms", finished().single().summary.title)
    }

    @Test
    fun `a draft goes on at the question where it was left`() {
        join(publish())
        val first = Shown(Task.New("form-1")).arrive()
        first.onScreen {
            answer("Name of the place", "Three Palms")
            choose("Does it work?", "Yes")
            answer("How deep is it?", "12")
            takePhoto()
            sign(R.string.fill_save_and_close)
            until("Leaving") { "back" in first.led }
        }
        first.close()
        val draft = drafts().single()
        assertEquals("Three Palms", draft.summary.title)
        assertArrayEquals(Photo.bytes, filesOf(draft).values.single())

        val second = Shown(Task.Draft(draft.summary.id), "place-2").arrive()
        second.onScreen {
            sees("A photo of the well")
            sees(R.string.fill_photo_remove)
            sees("Three Palms")
            next()
            press(R.string.fill_finalise)
            sees(R.string.collect_finished)
        }
        sync()
        assertEquals(1, app.server.packages.stored.size)
        assertArrayEquals(Photo.bytes, app.server.packages.records.values.single().files.single().bytes)
    }

    @Test
    fun `a form that was only looked at leaves nothing behind and one that is thrown away neither`() {
        join(publish())
        Shown(Task.New("form-1")).arrive().apply {
            onScreen {
                sees("Name of the place")
                sign(R.string.fill_close_form)
                until("Leaving") { "back" in led }
            }
            close()
        }
        assertTrue(drafts().isEmpty())
        Shown(Task.New("form-1"), "place-2").arrive().apply {
            onScreen {
                fillIn("Three Palms")
                until("Saving") { drafts().size == 1 }
                sign(R.string.common_more_options)
                press(R.string.fill_discard)
                press(R.string.fill_discard_yes)
                until("Leaving") { "back" in led }
            }
        }
        assertTrue(drafts().isEmpty())
        assertEquals(0, wait { vault.records.list(*RecordSummary.State.entries.toTypedArray()) }.size)
    }

    @Test
    fun `a correction takes the place of the record that the office asked about`() {
        join(publish())
        val instance = sendOne("Three Palms")
        review(instance, "Is it really 12 metres deep?")
        val old = finished().single().summary
        val place = Shown(Task.Correct(old.id)).arrive()
        place.onScreen {
            sees(R.string.fill_request)
            sees("Is it really 12 metres deep?")
            sees("Three Palms")
            shoot("correction")
            next()
            next()
            answer("How deep is it?", "21")
            sees(R.string.fill_photo_remove)
        }
        // It was begun and left. The way that began it now goes on with it.
        until("Saving") { drafts().any { "<depth>21</depth>" in it.answers.xml } }
        place.close()
        val again = Shown(Task.Correct(old.id), "place-2").arrive()
        again.onScreen {
            sees("A photo of the well")
            sees("Is it really 12 metres deep?")
            next()
            press(R.string.fill_save_correction)
            sees(R.string.collect_finished_correction)
            misses(R.string.collect_fill_another)
            press(R.string.common_close)
        }
        assertEquals("back", again.led.last { "answers" !in it })
        sync()
        val received = app.server.packages.records.values.last()
        assertEquals(2, app.server.packages.stored.size)
        assertEquals(instance, received.replaces)
        assertTrue("<depth>21</depth>" in received.xml)
        assertArrayEquals(Photo.bytes, received.files.single().bytes)
        app.server.review(received.instance, "approved")
        sync()
        assertEquals("approved", finished().first { it.summary.instance == received.instance }.summary.review)
    }

    @Test
    fun `one after another, each with the last one's answers where the form wants them`() {
        join(publish(xform = Forms.plain()))
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            answer("A secret word", "hush")
            answer("Village", "Palm Bend")
            answer("What was said", "All is well.")
            press(R.string.fill_finalise)
            press(R.string.collect_fill_another)
            answer("A secret word", "hush again")
            sees("Village")
            sees("Palm Bend")
        }
        // The new one has a draft of its own under the first words that are no secret.
        until("Saving") { drafts().any { "hush again" in it.answers.xml } }
        assertEquals("Palm Bend", drafts().single().summary.title)
        place.close()
        assertEquals(listOf("Palm Bend"), finished().map { it.summary.title })

        // After the end of the app this place shows the second record, not the first form anew.
        startAgain()
        place.again().arrive().onScreen {
            sees("Palm Bend")
            next()
            next()
            press(R.string.fill_finalise)
            sees(R.string.collect_finished)
        }
        sync()
        assertEquals(2, app.server.packages.records.size)
    }

    @Test
    fun `the last page says how the record goes on its way`() {
        join(publish("form-1", """{"settings":{"auto_send":false,"keep_sent_days":30,"allow_edit_sent":true}}"""), {
            publish("form-2")()
        })
        Shown(Task.New("form-1")).arrive().onScreen {
            fillIn("Three Palms")
            press(R.string.fill_finalise)
            sees(R.string.collect_finished_by_hand)
        }
        app.phone.network.facts.value = app.phone.network.facts.value.copy(offline = true)
        until("The news of it") { engine.state.value.connection == Connection.OFFLINE }
        Shown(Task.New("form-2"), "place-2").arrive().onScreen {
            fillIn("Old Bridge")
            press(R.string.fill_finalise)
            sees(R.string.collect_finished_offline)
        }
    }

    @Test
    fun `a lock loses nothing, not even what is half typed`() {
        join(publish())
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            answer("Name of the place", "Three Palms")
            choose("Does it work?", "Yes")
            type("How deep is it?", "12")
            wait { app.session.lock() }
            assertTrue(isLocked)
        }
        place.close()
        unlock()
        // It is the same place in the app, and it was opened for a new record.
        place.again().arrive().onScreen {
            sees("How deep is it?")
            sees("12")
            sees("Three Palms")
        }
        assertEquals(1, drafts().size)
    }

    @Test
    fun `Android ends the app and the person finds the same question`() {
        join(publish())
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            answer("Name of the place", "Three Palms")
            choose("Does it work?", "Yes")
            sees("How deep is it?")
            until("Saving") { drafts().any { "<works>yes</works>" in it.answers.xml } }
        }
        startAgain()
        place.again().arrive().onScreen { sees("How deep is it?") }
        assertEquals(1, drafts().size)
        place.close()
        // Another time it is a new record.
        Shown(Task.New("form-1"), "place-2").arrive().onScreen {
            sees("Name of the place")
            misses("Three Palms")
        }
    }

    @Test
    fun `a draft is open on one screen only`() {
        join(publish())
        val first = Shown(Task.New("form-1")).arrive()
        first.onScreen { answer("Name of the place", "Three Palms") }
        until("Saving") { drafts().size == 1 }
        val second = Shown(Task.Draft(drafts().single().summary.id), "place-2").arrive()
        assertEquals(FillStage.Refused(Refusal.Told(DeviceError.Code.OPEN_ELSEWHERE)), second.stage)
        first.close()
        second.holder.retry()
        until("The draft") { second.stage is FillStage.Open }
    }

    @Test
    fun `a form speaks the language of the app until the person chooses another`() {
        join(publish())
        val place = Shown(Task.New("form-1"))
        place.language = "bn"
        place.again().arrive().onScreen {
            sees("জায়গার নাম")
            sign(R.string.common_more_options)
            press(R.string.fill_form_language)
            press("English")
            answer("Name of the place", "Three Palms")
        }
        until("Saving") { drafts().size == 1 }
        place.close()
        val next = Shown(Task.New("form-1"), "place-2")
        next.language = "bn"
        next.again().arrive().onScreen { sees("Name of the place") }
    }

    @Test
    fun `whoever turned it on moves on with a finger`() {
        join(publish())
        val place = Shown(Task.New("form-1")).arrive()
        assertFalse(place.open.swipes)
        wait { vault.library.setSetting("swipe", "true") }
        assertTrue(place.again().arrive().open.swipes)
    }

    @Test
    fun `the form learns who fills it in, and nothing else`() {
        val asks = Forms.plain().replace(
            "<village/>",
            "<village/><who/><phone/><where/>"
        ).replace(
            "<bind nodeset=\"/data/said\"",
            """<bind nodeset="/data/who" type="string" jr:preload="property" jr:preloadParams="username"/>
               <bind nodeset="/data/phone" type="string" jr:preload="property" jr:preloadParams="phonenumber"/>
               <bind nodeset="/data/where" type="string" jr:preload="property" jr:preloadParams="deviceid"/>
               <bind nodeset="/data/said""""
        )
        join(publish(xform = asks), {
            app.server.put("account", "me", json("""{"name":"Rahima Khatun","properties":{"phone":"01700000000"}}"""))
        })
        Shown(Task.New("form-1")).arrive().onScreen { answer("A secret word", "hush") }
        until("Saving") { drafts().size == 1 }
        val xml = drafts().single().answers.xml
        assertTrue(xml, "<who>Rahima Khatun</who><phone>01700000000</phone><where>phone-1</where>" in xml)
    }
}
