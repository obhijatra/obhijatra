// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment

/** Where the way back leads from every place, with the button or movement of the phone. */
internal class WaysBackTest : WholeApp() {
    @Test
    fun `from the four at the foot to the forms, and from there out of the app`() {
        works()
        for (tab in listOf(R.string.collect_drafts, R.string.collect_outbox, R.string.collect_more)) {
            hand.press(tab)
            settle()
            hand.goBack()
            arrivesAt(Main.FORMS)
        }
        assertFalse(model.places.now.value.mayGoBack)
        hand.goBack()
        assertTrue("Android has the app put away", window.get().isFinishing || window.get().isTaskRoot)
        arrivesAt(Main.FORMS)
    }

    @Test
    fun `from every place of work to where the person came from`() = everyPlace("normal")

    @Test
    fun `the same on a small phone with large text`() {
        RuntimeEnvironment.setQualifiers("w320dp-h640dp-xhdpi")
        RuntimeEnvironment.setFontScale(2f)
        everyPlace("large", Language.BANGLA)
    }

    private fun everyPlace(look: String, language: Language = Language.ENGLISH) {
        works(language = language)
        val record = finishedRecord()
        val places = listOf(
            WorkPlace.Record(record),
            WorkPlace.Answers(record),
            WorkPlace.Keys("form-1"),
            WorkPlace.Messages,
            WorkPlace.Message("none"),
            WorkPlace.Lists,
            WorkPlace.SharedList("none"),
            WorkPlace.Entry("none", "none"),
            WorkPlace.Settings,
            WorkPlace.ChangePin,
            WorkPlace.About,
            WorkPlace.Licences,
            WorkPlace.Leave,
            WorkPlace.NewRecord("form-1"),
            WorkPlace.NewRecord("none"),
            WorkPlace.Draft("none"),
            WorkPlace.Correction(record),
            WorkPlace.Correction("none")
        )
        for (from in listOf(Main.FORMS, Main.MORE)) {
            for (place in places) {
                goTo(from)
                goTo(place)
                settle()
                hand.until("$place has more to read than its name") { hand.onTheScreen().size > 1 }
                if (from == Main.FORMS) {
                    lookFor("$place")
                    shoot("$look-%02d".format(places.indexOf(place)))
                }
                hand.goBack()
                // Whatever has answers in it does not go without a question.
                if (hand.shows(R.string.android_form_leave_ask)) hand.press(R.string.fill_save_draft)
                arrivesAt(from)
            }
        }
        allCanUseIt()
    }

    @Test
    fun `out of joining, for the first person and for the next one`() {
        open()
        hand.press("English")
        arrivesAt(Place.Joining(EnrolDestination.Join))
        hand.press(R.string.collect_join_by_hand)
        arrivesAt(Place.Joining(EnrolDestination.TypeCode))
        hand.goBack()
        arrivesAt(Place.Joining(EnrolDestination.Join))
        hand.goBack()
        arrivesAt(Place.Joining(EnrolDestination.ChooseLanguage))
        assertFalse("nobody has worked here yet", model.places.now.value.mayGoBack)
    }

    @Test
    fun `from adding a person to where that was chosen, also from the lock`() {
        works()
        goTo(Main.MORE)
        hand.press(R.string.collect_add_person)
        arrivesAt(Place.Joining(EnrolDestination.Join))
        hand.goBack()
        arrivesAt(Main.MORE)
        lock()
        hand.press(R.string.collect_add_person)
        arrivesAt(Place.Joining(EnrolDestination.Join))
        hand.goBack()
        arrivesAt(Place.Lock)
        assertFalse("the lock cannot be gone round", model.places.now.value.mayGoBack)
        unlocks()
        arrivesAt(Main.MORE)
    }

    /** The office has it and allows a correction. */
    private fun finishedRecord(): String {
        beginsARecord()
        hand.choose(WaterPoint.works, WaterPoint.no)
        fillsInTheRest()
        hand.press(R.string.collect_to_forms)
        exchange()
        server.review(server.packages.stored.single(), "has_issues", """{"note":"Look again","may_edit":true}""")
        exchange()
        return app.run { session.now.value.working!!.vault.records.list(RecordSummary.State.SENT).single().id }
    }
}
