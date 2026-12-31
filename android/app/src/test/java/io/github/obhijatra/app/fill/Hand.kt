// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import android.graphics.Bitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.text.AnnotatedString
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import java.io.File
import org.robolectric.RuntimeEnvironment

/** What a person does with it. Each step waits for what it needs; after the app has died nothing happens. */
@OptIn(ExperimentalTestApi::class)
internal class Hand(val ui: ComposeUiTest, private val test: FillTest) {
    private val isDead get() = test.isDead

    fun word(id: Int, vararg values: Pair<String, Any>): String = RuntimeEnvironment.getApplication().words(id, *values)

    private fun has(what: SemanticsMatcher) = ui.onAllNodes(what).fetchSemanticsNodes().isNotEmpty()

    private fun find(what: SemanticsMatcher, name: String) = try {
        test.until(name) {
            ui.waitForIdle()
            if (!isDead && !has(what)) scrollTo(what)
            isDead || has(what)
        }
    } catch (e: IllegalStateException) {
        throw AssertionError("${e.message} Instead there is: ${said()}", e)
    }

    private fun said(): List<String> = ui.onAllNodes(hasText("", substring = true)).fetchSemanticsNodes().flatMap {
        val fields = listOfNotNull(it.config.getOrNull(SemanticsProperties.EditableText))
        (it.config.getOrNull(SemanticsProperties.Text).orEmpty() + fields).map(AnnotatedString::text)
    }

    private fun scrollTo(what: SemanticsMatcher) {
        val lists = ui.onAllNodes(hasScrollToNodeAction())
        if (lists.fetchSemanticsNodes().isEmpty()) return
        try {
            lists.onFirst().performScrollToNode(what)
        } catch (_: AssertionError) {
            // Not on this page, or not yet.
        }
    }

    fun shows(text: String): Boolean {
        ui.waitForIdle()
        return has(hasText(text, substring = true))
    }

    fun shows(id: Int) = shows(word(id))

    fun sees(text: String) = find(hasText(text, substring = true), text)

    fun sees(id: Int, vararg values: Pair<String, Any>) = sees(word(id, *values))

    fun seesPicture(id: Int) = find(hasContentDescription(word(id)), word(id))

    fun misses(text: String) = check(!shows(text)) { "$text is there." }

    fun misses(id: Int) = misses(word(id))

    fun press(text: String) = press(hasText(text), text)

    fun press(id: Int, vararg values: Pair<String, Any>) = press(word(id, *values))

    /** A button that is only a sign. */
    fun sign(id: Int) = press(hasContentDescription(word(id)), word(id))

    private fun press(what: SemanticsMatcher, name: String) {
        val button = what and hasClickAction() and isEnabled()
        find(button, name)
        if (!isDead) {
            // It may lie below what a small screen shows.
            if (has(button and hasAnyAncestor(hasScrollAction()))) ui.onAllNodes(button).onLast().tryScrollTo()
            ui.onAllNodes(button).onLast().performClick()
        }
        ui.waitForIdle()
    }

    private fun SemanticsNodeInteraction.tryScrollTo() = try {
        performScrollTo().let {}
    } catch (_: AssertionError) {
        // It stands beside what scrolls.
    }

    /** Types the answer to this question and goes on. */
    fun answer(question: String, text: String) {
        type(question, text)
        pass(question)
    }

    fun type(question: String, text: String) {
        sees(question)
        find(hasSetTextAction(), "A field")
        if (!isDead) ui.onAllNodes(hasSetTextAction()).onFirst().performTextReplacement(text)
        ui.waitForIdle()
    }

    fun choose(question: String, choice: String) {
        sees(question)
        press(choice)
        pass(question)
    }

    fun next() = press(R.string.common_next)

    /** Goes on from this question, and waits until another page is there. */
    fun pass(question: String) = turn(question, ::next)

    /** The other way, with the button of the phone. */
    fun goBackFrom(shown: String) = turn(shown) {
        val activity = (ui as AndroidComposeUiTest<*>).activity!!
        ui.runOnUiThread { activity.onBackPressedDispatcher.onBackPressed() }
    }

    private fun turn(from: String, by: () -> Unit) {
        sees(from)
        if (!isDead) by()
        test.until("Another page") { isDead || !shows(from) }
    }

    fun takePhoto() {
        press(R.string.fill_photo_take)
        press("Click")
        sees(R.string.fill_photo_remove)
    }

    /** Fills in the form about a well, or what is still missing in it, up to the end. */
    fun fillIn(name: String = "Three Palms") {
        val steps = mapOf(
            "Name of the place" to { answer("Name of the place", name) },
            "Does it work?" to { choose("Does it work?", "Yes") },
            "How deep is it?" to { answer("How deep is it?", "12") },
            "A photo of the well" to {
                if (!shows(R.string.fill_photo_remove)) takePhoto()
                pass("A photo of the well")
            }
        )
        while (true) {
            test.until("A page") { isDead || shows(R.string.fill_end) || steps.keys.any(::shows) }
            val step = steps.entries.find { !isDead && shows(it.key) } ?: return
            step.value()
        }
    }

    fun finish() {
        press(R.string.fill_finalise)
        sees(R.string.collect_finished)
    }

    fun finishCorrection() {
        press(R.string.fill_save_correction)
        sees(R.string.collect_finished_correction)
    }

    /** A picture for the person who writes the tests. */
    fun shoot(name: String) {
        ui.waitForIdle()
        val to = File("build/outputs/pictures").apply { mkdirs() }
        File(to, "$name.png").outputStream().use {
            ui.onAllNodes(isRoot()).onLast().captureToImage().asAndroidBitmap()
                .compress(Bitmap.CompressFormat.PNG, 100, it)
        }
    }
}
