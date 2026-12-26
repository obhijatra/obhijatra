// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.graphics.Color
import android.graphics.drawable.ColorDrawable
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.hasText
import androidx.compose.ui.text.TextLayoutResult
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Language, colours and the size of the text change at once, wherever somebody chooses them. */
internal class SettingsAtOnceTest : WholeApp() {
    @Test
    fun `in the settings`() {
        works()
        hand.press(R.string.collect_more)
        hand.press(R.string.collect_settings)
        arrivesAt(WorkPlace.Settings)
        shoot("before")
        hand.press(R.string.common_theme)
        hand.press(R.string.common_theme_dark)
        hand.until("it is dark") { ground() < 0.1 }
        val before = heightOf(word(R.string.common_theme))
        hand.press(R.string.common_text_size)
        hand.press("160%")
        hand.until("the text is larger") { heightOf(word(R.string.common_theme)) > before * 1.3 }
        hand.press(R.string.common_language)
        hand.press("বাংলা")
        afterChoosing(Language.BANGLA)
        hand.sees("ভাষা ও চেহারা")
        assertEquals("ভাষা ও চেহারা", word(R.string.collect_language_and_looks))
        shoot("after")
        assertTrue("still dark", ground() < 0.1)
        hand.goBack()
        arrivesAt(Main.MORE)
        hand.press(R.string.collect_forms)
        hand.sees(WaterPoint.title)
    }

    @Test
    fun `in the menu of a form, which stays where it is`() {
        works()
        beginsARecord()
        hand.press(R.string.common_more_options)
        hand.press(R.string.fill_looks)
        hand.press(R.string.common_theme_dark)
        hand.until("it is dark") { ground() < 0.1 }
        shoot("in-a-form")
        hand.press("বাংলা")
        afterChoosing(Language.BANGLA)
        hand.press(R.string.common_close)
        hand.sees(WaterPoint.title)
        // The questions stay in the language that was chosen for them.
        hand.sees(WaterPoint.works.english)
        shoot("in-a-form-after")
    }

    private fun word(id: Int) = hand.word(id)

    /** How light it is behind everything, from 0 to 1. */
    private fun ground() = Color.luminance((window.get().window.decorView.background as ColorDrawable).color)

    private fun heightOf(text: String): Int {
        val layouts = mutableListOf<TextLayoutResult>()
        val node = compose.onAllNodes(hasText(text), useUnmergedTree = true).fetchSemanticsNodes().first()
        node.config[SemanticsActions.GetTextLayoutResult].action!!(layouts)
        return layouts.first().size.height
    }
}
