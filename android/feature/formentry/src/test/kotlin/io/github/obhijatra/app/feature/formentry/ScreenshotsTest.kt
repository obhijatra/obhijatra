// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeRight
import io.github.obhijatra.app.capture.place.PlaceState
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import java.io.IOException
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.annotation.Config

/**
 * Every screen of a form in the hands of everyone. The checker looks at each; the pictures are for people, in
 * `build/outputs/roborazzi`.
 */
@Config(sdk = [36])
internal class ScreenshotsTest : FormTest() {
    /** The usual phone in both languages, and the smallest one with the largest letters. */
    private val usual = listOf(Look.English, Look.Bangla, Look.EnglishSmallLarge, Look.BanglaSmallLarge)
    private val dark = usual + Look.Dark + Look.DarkHighVisibility

    private fun scene(
        name: String,
        looks: List<Look> = usual,
        form: TestForm = Household.form(),
        correction: Correction? = null,
        phone: Phone = Phone(),
        walk: Walk.() -> Unit
    ) = looks.forEach { shoot(name, it, form, correction = correction, phone = phone, walk = walk) }

    @Test
    fun words() = listOf("welcome", "head", "house", "story").forEach { scene("q-$it") { goTo(it) } }

    @Test
    fun numbers() = listOf("people", "rice", "health").forEach { scene("q-$it") { goTo(it) } }

    @Test
    fun times() = listOf("visit", "moved", "built", "start", "meeting").forEach { scene("q-$it") { goTo(it) } }

    @Test
    fun choices() = listOf("water", "goods", "village", "month", "needs", "consent").forEach {
        scene("q-$it") { goTo(it) }
    }

    @Test
    fun files() = listOf("photo", "card", "place", "paper", "sign", "voice").forEach { scene("q-$it") { goTo(it) } }

    @Test
    fun together() = listOf("member", "animals").forEach { scene("q-$it") { goTo(it) } }

    @Test
    fun `a mistake alone`() = scene("mistake", dark) {
        goTo("people")
        type("33")
        next()
    }

    @Test
    fun `an answer that is missing`() = scene("missing") {
        goTo("water")
        next()
    }

    @Test
    fun `several mistakes on a page`() = scene("mistakes") {
        goTo("animals")
        type("12a")
        next()
    }

    @Test
    fun `text that cannot be read`() = scene("unread") {
        goTo("visit")
        type("31/02/2026")
        next()
    }

    @Test
    fun menu() = scene("menu", dark) {
        goTo("house")
        menu()
    }

    @Test
    fun `leaving at the first question`() = scene("leave") {
        goTo("house")
        type("12")
        goTo("welcome")
        back()
    }

    @Test
    fun `sheets from the menu`() {
        scene("language") {
            menu()
            press(R.string.fill_form_language)
        }
        scene("help") {
            menu()
            press(R.string.common_help)
        }
        scene("discard") {
            menu()
            press(R.string.fill_discard)
        }
    }

    @Test
    fun contents() = scene("contents", dark) {
        goTo("head")
        type("Rahima Khatun")
        goTo("house")
        menu()
        press(R.string.fill_contents)
        settle()
    }

    @Test
    fun `lists over the form`() {
        scene("list") {
            goTo("month")
            openList(say("In which month?", "কোন মাসে?"))
        }
        scene("search") {
            goTo("village")
            search("59", left = 2)
        }
    }

    @Test
    fun `sheets for a day and a time`() {
        scene("day") {
            goTo("visit")
            sign(R.string.common_date_choose)
        }
        scene("time") {
            goTo("start")
            sign(R.string.fill_time_choose)
        }
    }

    @Test
    fun repeats() {
        scene("entries", dark) {
            people()
            goTo("member")
        }
        scene("entry") {
            people()
        }
        scene("add-another") {
            people()
            next()
        }
        scene("delete-entry") {
            people()
            goTo("member")
            remove()
        }
        scene("deleted-entry") {
            people()
            goTo("member")
            remove()
            press(R.string.fill_entry_remove)
        }
    }

    private fun Walk.remove() {
        val title = word(R.string.fill_entry_title, "label" to memberName(), "n" to 2)
        sign(R.string.fill_entry_options, "title" to title)
        press(R.string.fill_entry_delete, "title" to title)
    }

    private fun Walk.memberName() = say("Household member", "খানার সদস্য")

    /** Two members, the second of whom still needs an age. */
    private fun Walk.people() {
        goTo("member")
        press(R.string.fill_entry_add, "label" to memberName())
        type("Rahima Khatun")
        next()
        type("42")
        next()
        press(R.string.common_add)
        type("Abdul Karim")
        next()
    }

    @Test
    fun `the end`() {
        scene("end-problems", dark) {
            goTo("animals")
            state.goToEnd()
            settle()
        }
        val short = TestForm("Water points").named("/data/name")
            .ask("name", "Name of the place", "জায়গার নাম")
            .ask("note", "Anything else?", "আর কিছু?")
        scene("end", dark, short) {
            type("Three Palms")
            next()
            next()
        }
        scene("finished", dark, short) {
            type("Three Palms")
            next()
            next()
            press(R.string.fill_finalise)
        }
    }

    @Test
    fun corrections() {
        val note = "The number of people does not fit the photo. Please check it with the household."
        val correction = Correction(note, "Farzana", listOf("people", "water"))
        scene("request", dark, correction = correction) {}
        scene("request-question", correction = correction) {
            press(say("How many people usually live here?", "এই খানায় সাধারণত কতজন মানুষ থাকেন?"))
        }
        scene("request-changed", correction = correction) {
            press(say("How many people usually live here?", "এই খানায় সাধারণত কতজন মানুষ থাকেন?"))
            type("6")
            press(R.string.fill_request_back)
        }
    }

    @Test
    fun `what does not work`() {
        scene("not-saved") {
            goTo("house")
            type("12")
            host.failure = IOException("full")
            next()
            later(1_000)
            await { state.save.failure != null }
        }
        scene("photo-waits", phone = TestPhone.with()) {
            goTo("photo")
            press(R.string.fill_photo_take)
            host.failure = HostProblem("storage_full")
            press("Click")
            sees(R.string.android_form_file_forget)
        }
        scene("not-yet", form = TestForm().ask("way", "Walk along the field", "জমির ধার ধরে হাঁটুন", "geoshape")) {}
    }

    @Test
    fun `answers that are files`() {
        scene("photo-given", phone = TestPhone.with()) {
            goTo("photo")
            press(R.string.fill_photo_take)
            press("Click")
            later(100)
            await {
                ui.onAllNodesWithContentDescription(word(R.string.fill_photo_given)).fetchSemanticsNodes().size == 1
            }
        }
        scene("signing", dark) {
            goTo("sign")
            press(R.string.fill_sign)
            ui.onNodeWithContentDescription(word(R.string.fill_draw_here)).performTouchInput { swipeRight() }
            settle()
        }
        scene("file-given") {
            goTo("paper")
            val paper = state.view.page!!.questions.single()
            state.answers.giveFile(paper, "application/pdf", "land.pdf", { byteArrayOf(1, 2, 3).inputStream() })
            settle()
        }
    }

    @Test
    fun places() {
        scene("place-not-allowed") {
            goTo("place")
            press(R.string.fill_place_use)
        }
        TestPhone.allowPlace()
        scene("place-waiting", dark, phone = TestPhone.with(TestPhone.fair)) {
            goTo("place")
            press(R.string.fill_place_use)
        }
        scene("place-given", dark, phone = TestPhone.with()) {
            goTo("place")
            press(R.string.fill_place_use)
        }
    }

    @Test
    fun `a place nobody asks about`() = scene(
        "place-silently",
        form = TestForm().notePlace("where").ask("name", "Name", "নাম"),
        phone = TestPhone.with(PlaceState.NotAllowed)
    ) {
        await { ui.onAllNodes(isRoot()).fetchSemanticsNodes().size > 1 }
    }

    @Test
    fun `answers that are there`() {
        scene("chosen", dark) {
            goTo("water")
            press(say("Tube well", "নলকূপ"))
        }
        scene("range-given", dark) {
            goTo("health")
            ui.onNode(SemanticsMatcher.keyIsDefined(SemanticsActions.SetProgress))
                .performSemanticsAction(SemanticsActions.SetProgress) { assertTrue(it(7f)) }
            settle()
        }
        scene("ranked") {
            goTo("needs")
            press(R.string.fill_rank_keep)
        }
        scene("date-given") {
            goTo("visit")
            type("16.12.2026")
        }
    }

    @Test
    fun `entries on one page`() = scene(
        "entries-together",
        form = TestForm().group("trees", "Trees", "গাছ", "field-list") {
            repeat("tree", "Tree", "গাছ") {
                ask("kind", "What kind is it?", "এটি কোন গাছ?", rules = "required=\"true()\"")
                ask("height", "Height in metres", "উচ্চতা (মিটার)", "int")
            }
        }
    ) {
        press(R.string.fill_entry_add, "label" to say("Tree", "গাছ"))
        type(say("Mango", "আম"))
    }

    @Test
    fun `more about a question`() {
        scene("guidance") {
            goTo("head")
            press(R.string.fill_guidance)
        }
        scene(
            "choices-with-pictures",
            form = TestForm().choose(
                "well",
                "Which kind of well is it?",
                "এটি কোন ধরনের নলকূপ?",
                Triple("shallow", "Shallow tube well", "অগভীর নলকূপ"),
                Triple("deep", "Deep tube well", "গভীর নলকূপ"),
                picture = "well.png"
            )
        ) { await { state.gallery.pictures.known(Pictures.keyOf("well.png", PictureSide.THUMB)) != null } }
    }
}
