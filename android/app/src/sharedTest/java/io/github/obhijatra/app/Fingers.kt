// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Context
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.SemanticsNodeInteractionsProvider
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isDialog
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextReplacement
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.inAppLanguage
import io.github.obhijatra.app.core.strings.words

/**
 * What a person does with the app: reading, pressing, typing. Every step waits until what it needs is there, on a
 * made-up phone as well as on an emulator. The wording is that of the language in which the app is shown.
 */
abstract class Fingers(protected val ui: SemanticsNodeInteractionsProvider, protected val context: Context) {
    /** Lets the app do its work until this is so; fails when it takes too long. */
    protected abstract fun waitUntil(what: String, isSo: () -> Boolean)

    /** The button, or the movement, with which the phone leads back. */
    abstract fun goBack()

    fun until(what: String, isSo: () -> Boolean) = try {
        waitUntil(what, isSo)
    } catch (e: Throwable) {
        throw AssertionError("Waited in vain until $what. There was: ${onTheScreen()}", e).also(::failed)
    }

    /** For a picture of what is wrong. */
    protected open fun failed(why: Throwable) = Unit

    // ---- Words ----

    fun word(id: Int, vararg values: Pair<String, Any>): String = context.inAppLanguage().words(id, *values)

    fun word(said: Said): String =
        if (LanguageChoice.shown(context.inAppLanguage()) == Language.BANGLA) said.bangla else said.english

    /** Everything that is written on the screen, for the message when a step fails. */
    fun onTheScreen(): List<String> = try {
        ui.onAllNodes(hasText("", substring = true)).fetchSemanticsNodes().flatMap {
            val field = it.config.getOrNull(SemanticsProperties.EditableText)
            (it.config.getOrNull(SemanticsProperties.Text).orEmpty() + listOfNotNull(field)).map { said -> said.text }
        }
    } catch (e: IllegalStateException) {
        listOf("nothing that could be read: ${e.message}")
    }

    // ---- Reading ----

    private fun has(what: SemanticsMatcher) = try {
        ui.onAllNodes(what).fetchSemanticsNodes().isNotEmpty()
    } catch (_: IllegalStateException) {
        // Between two windows there is nothing on the screen.
        false
    }

    fun shows(text: String) = has(hasText(text, substring = true) or hasContentDescription(text, substring = true))

    fun shows(id: Int, vararg values: Pair<String, Any>) = shows(word(id, *values))

    fun sees(text: String) {
        val what = hasText(text, substring = true) or hasContentDescription(text, substring = true)
        until("\"$text\" is there") { has(what) || comesBySliding(what) }
    }

    fun sees(id: Int, vararg values: Pair<String, Any>) = sees(word(id, *values))

    fun sees(said: Said) = sees(word(said))

    fun misses(text: String) = until("\"$text\" is gone") { !shows(text) }

    fun misses(id: Int, vararg values: Pair<String, Any>) = misses(word(id, *values))

    /** A long list draws only what can be seen. */
    private fun comesBySliding(what: SemanticsMatcher): Boolean {
        val lists = ui.onAllNodes(hasScrollToNodeAction())
        if (!has(hasScrollToNodeAction())) return false
        return try {
            lists.onLast().performScrollToNode(what)
            has(what)
        } catch (_: AssertionError) {
            // Not in this list, or not yet.
            false
        }
    }

    // ---- Pressing ----

    fun press(text: String) =
        press((hasText(text) or hasContentDescription(text) or leadsTo(text)) and hasClickAction(), text)

    fun press(id: Int, vararg values: Pair<String, Any>) = press(word(id, *values))

    fun press(said: Said) = press(word(said))

    /** The button of a question that lies over the screen, which may be named like the one that led there. */
    fun confirm(id: Int) = press(hasText(word(id)) and hasClickAction() and hasAnyAncestor(isDialog()), word(id))

    /** Something whose words are only a part of what it says, such as a row with a name and more about it. */
    fun pressRow(text: String) = press(hasText(text, substring = true) and hasClickAction(), text)

    /** What a screen reader says of a button that shows something else, such as how far the sending is. */
    private fun leadsTo(text: String) = SemanticsMatcher("leads to \"$text\"") {
        it.config.getOrNull(SemanticsActions.OnClick)?.label == text
    }

    private fun press(what: SemanticsMatcher, name: String) {
        val button = what and isEnabled()
        until("\"$name\" can be pressed") { has(button) || comesBySliding(button) }
        // It may lie below what a small screen shows.
        if (has(button and hasAnyAncestor(hasScrollAction()))) ui.onAllNodes(button).onLast().slideThere()
        ui.onAllNodes(button).onLast().performClick()
    }

    private fun SemanticsNodeInteraction.slideThere() = try {
        performScrollTo().let {}
    } catch (_: AssertionError) {
        // It stands beside what moves.
    }

    /** Enters a PIN with the keys of the app. */
    fun enter(pin: String) {
        for (digit in pin) {
            val key = hasText(context.inAppLanguage().formats.digits("$digit")) and hasClickAction() and isEnabled()
            until("the key $digit can be pressed") { has(key) }
            ui.onAllNodes(key).onFirst().performClick()
        }
    }

    fun type(text: String, field: Int = 0) {
        until("something can be typed") { ui.onAllNodes(hasSetTextAction()).fetchSemanticsNodes().size > field }
        ui.onAllNodes(hasSetTextAction())[field].performTextReplacement(text)
    }

    // ---- A form ----

    /** Goes on to the next page, and waits until it is there. */
    fun next(from: Said) {
        press(R.string.common_next)
        misses(word(from))
    }

    fun answer(question: Said, text: String) {
        sees(question)
        type(text)
        next(question)
    }

    fun choose(question: Said, choice: Said) {
        sees(question)
        press(choice)
        next(question)
    }

    /** In the digits of the language in which the app is shown. */
    fun digits(number: String): String = context.inAppLanguage().formats.digits(number)

    /** Goes to the end of the form from any page before it that needs no answer. */
    fun finish(button: Int, done: Int) {
        sees(R.string.fill_end)
        press(button)
        sees(done)
    }
}
