// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isSelectable
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.strings.R
import java.util.concurrent.CountDownLatch
import org.junit.Assert.assertEquals
import org.junit.Test

/** Pictures and sounds of choices, which can be slow, and which can be missing. */
internal class ChoiceMediaTest : FormTest() {
    private fun wells(picture: String) = TestForm("Water points").choose(
        "well",
        "Which kind of well is it?",
        "এটি কোন ধরনের নলকূপ?",
        Triple("shallow", "Shallow tube well", "অগভীর নলকূপ"),
        Triple("deep", "Deep tube well", "গভীর নলকূপ"),
        picture = picture
    )

    @Test
    fun `no row moves away under a finger when its picture comes`() {
        val state = open(wells("well.png"))
        val reading = CountDownLatch(1).also { host.reading = it }
        show(state) {
            fun place() = ui.onNode(hasText("Deep tube well") and isSelectable()).fetchSemanticsNode().boundsInRoot
            val before = place()
            reading.countDown()
            await { state.gallery.pictures.known(Pictures.keyOf("well.png", PictureSide.THUMB)) != null }
            assertEquals(before, place())
        }
    }

    @Test
    fun `a picture that is missing is told, for the words alone may not say what is meant`() {
        for (look in listOf(Look.English, Look.Bangla, Look.BanglaSmallLarge)) {
            shoot("choice-picture-missing", look, wells("lost.png")) {
                val told = word(R.string.fill_file_missing, "name" to "lost.png")
                await { ui.onAllNodes(hasText(told)).fetchSemanticsNodes().size == 2 }
            }
        }
    }

    @Test
    fun `a sound that cannot be played is told where it was asked for`() {
        val form = TestForm("Water points").choose(
            "bird",
            "Which bird was it?",
            "কোন পাখি ছিল?",
            Triple("koel", "Koel", "কোকিল"),
            Triple("myna", "Myna", "শালিক"),
            sound = "lost.mp3"
        )
        show(open(form)) {
            sign(R.string.fill_sound_play, "label" to "Koel")
            val told = word(R.string.fill_sound_failed, "label" to "Koel")
            await { ui.onAllNodes(hasText(told)).fetchSemanticsNodes().size == 1 }
        }
    }
}
