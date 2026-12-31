// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Intent
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.places.Place
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

/** Several people, links that other apps hand over, and what the office does to a phone. */
internal class OnePhoneTest : WholeApp() {
    @Test
    fun `two people use one phone and see only their own work`() {
        works("Rahima Khatun")
        beginsARecord()
        // The second one opens a link while a form of the first one is on the screen.
        share("Please join: ${app.below.link("Karim Mia")}")
        arrivesAt(Place.Joining(EnrolDestination.CheckServer))
        hand.press(R.string.collect_join_now)
        hand.sees(R.string.collect_welcome, "name" to "Karim Mia")
        choosesPin(OTHER_PIN)
        hand.press(R.string.collect_to_forms)
        arrivesAt(Main.FORMS)
        hand.sees(WaterPoint.title)
        hand.misses("Three Palms")
        hand.press(R.string.collect_more)
        hand.sees(R.string.collect_more_intro, "name" to "Karim Mia", "site" to "Test Organisation")
        shoot("more-of-two")
        hand.press(R.string.collect_lock_or_change)
        arrivesAt(Place.Lock)
        shoot("lock-of-two")
        hand.press(R.string.collect_someone_else)
        hand.sees(R.string.collect_who)
        shoot("who-is-working")
        hand.pressRow("Rahima Khatun")
        hand.misses("Karim Mia")
        unlocks()
        arrivesAt(Main.FORMS)
        hand.sees(R.string.collect_go_on)
        hand.pressRow("Three Palms")
        hand.sees(WaterPoint.works)
    }

    @Test
    fun `whoever does not join after all is back at their work`() {
        works()
        share("Please join: ${app.below.link("Karim Mia")}")
        arrivesAt(Place.Joining(EnrolDestination.CheckServer))
        hand.sees(R.string.collect_join_found)
        hand.press(R.string.common_cancel)
        hand.goBack()
        arrivesAt(Main.FORMS)
    }

    @Test
    fun `a shared text is taken up once`() {
        val link = "Join: ${app.below.link()}"
        val check = Place.Joining(EnrolDestination.CheckServer)
        val join = Place.Joining(EnrolDestination.Join)
        open(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, link))
        hand.press("English")
        arrivesAt(check)
        hand.sees(R.string.collect_join_found)
        hand.goBack()
        arrivesAt(join)
        turn()
        settle()
        arrivesAt(join)
        share(link)
        arrivesAt(check)
        hand.goBack()
        arrivesAt(join)
        // The same intent comes again when somebody opens the app from the list of recent apps.
        share(link) { addFlags(Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) }
        share(link) { action = Intent.ACTION_MAIN }
        settle()
        arrivesAt(join)
        share("Good morning")
        settle()
        arrivesAt(join)
    }

    @Test
    fun `a message is announced, read and then no longer new`() {
        works()
        val words = buildJsonObject {
            put("title", "Rain tomorrow")
            put("body", "Stay at home until noon.")
            put("from", "Test Organisation")
            put("at", app.below.phone.now())
        }
        server.put("message", "m-1", words)
        exchange()
        hand.press(R.string.collect_more)
        hand.sees(R.string.collect_unread_count, "n" to 1)
        hand.press(R.string.collect_messages)
        hand.pressRow("Rain tomorrow")
        arrivesAt(WorkPlace.Message("m-1"))
        hand.sees("Stay at home until noon.")
        shoot("message")
        hand.goBack()
        arrivesAt(WorkPlace.Messages)
        hand.goBack()
        arrivesAt(Main.MORE)
        hand.misses(R.string.collect_unread_count, "n" to 1)
    }

    @Test
    fun `the office empties the phone while a form is open`() {
        works()
        beginsARecord()
        server.order("order-1", """{"type":"wipe","records":"send"}""", server.devices.values.single().id)
        exchange()
        hand.sees(R.string.collect_emptied)
        hand.misses("Three Palms")
        shoot("emptied")
        assertEquals(emptyList<Any>(), session.now.value.people)
        turn()
        hand.sees(R.string.collect_emptied)
        assertFalse("nobody comes back to the form", model.places.now.value.mayGoBack)
    }

    private companion object {
        const val OTHER_PIN = "730461"
    }
}
