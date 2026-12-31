// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.view.KeyEvent
import androidx.compose.ui.semantics.SemanticsActions
import io.github.obhijatra.app.core.designsystem.testing.Keyboard
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import org.junit.Assert.assertEquals
import org.junit.Test
import org.robolectric.annotation.Config

/** Unlocking, a record and the way to the outbox with a keyboard alone, on the smallest screen with the largest letters. */
@Config(qualifiers = "w320dp-h470dp-xhdpi", fontScale = 2f)
internal class WithoutTouchTest : WholeApp() {
    private fun aRecord(language: Language) {
        works(language = language)
        lock()
        val keys = Keyboard(compose, ::settle)

        fun choose(words: Int) = keys.choose(hand.word(words))

        /** The next key goes on from here, and everything on the screen can be reached. */
        fun arrives(at: String) {
            hand.until("the focus is at $at") { at in keys.focused.orEmpty() }
            assertEquals(at, emptyList<String>(), keys.missed())
        }

        // Nobody has to look for the first box: digits go into the PIN wherever the focus is.
        keys.type(GOOD_PIN)
        keys.press(KeyEvent.KEYCODE_ENTER)
        arrivesAt(Main.FORMS)
        settle()
        keys.choose(hand.word(WaterPoint.title))
        arrives(hand.word(WaterPoint.name))
        while (SemanticsActions.SetText !in keys.focus()!!.config) keys.press(KeyEvent.KEYCODE_TAB)
        keys.type("Three Palms")
        keys.press(KeyEvent.KEYCODE_ENTER)
        arrives(hand.word(WaterPoint.works))
        keys.choose(hand.word(WaterPoint.no))
        choose(R.string.common_next)
        arrives(hand.word(WaterPoint.visited))
        choose(R.string.common_next)
        arrives(hand.word(WaterPoint.photo))
        choose(R.string.common_next)
        arrives(hand.word(R.string.fill_end))
        choose(R.string.fill_finalise)
        arrives(hand.word(R.string.collect_finished))
        choose(R.string.collect_to_forms)
        arrivesAt(Main.FORMS)
        choose(R.string.collect_outbox)
        arrivesAt(Main.OUTBOX)
        hand.until("it is sent") { server.packages.stored.isNotEmpty() }
        settle()
        // On so small a screen the list begins with words alone, which the keys move on.
        keys.press(KeyEvent.KEYCODE_PAGE_DOWN)
        keys.choose("Three Palms")
        hand.until("the record is there") { (place as? Place.Working)?.at is WorkPlace.Record }
        settle()
        assertEquals("the record", emptyList<String>(), keys.missed())
        choose(R.string.common_back)
        arrivesAt(Main.OUTBOX)
    }

    @Test
    fun `a record is made and followed to the outbox`() = aRecord(Language.ENGLISH)

    @Test
    fun `a record is made and followed to the outbox in Bangla`() = aRecord(Language.BANGLA)
}
