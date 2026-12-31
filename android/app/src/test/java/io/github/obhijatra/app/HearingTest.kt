// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.designsystem.testing.ScreenReader
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.work.WorkPlace
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Somebody who hears the app is told where they are, wherever they go. */
internal class HearingTest : WholeApp() {
    @Test
    fun `each place says its name when somebody comes there`() = everyPlaceSaysItsName(Language.ENGLISH)

    @Test
    fun `each place says its name in Bangla`() = everyPlaceSaysItsName(Language.BANGLA)

    private fun everyPlaceSaysItsName(language: Language) {
        works(language = language)
        settle()
        val ear = ScreenReader(compose.mainClock, ::settle)

        fun hears(name: Int, act: () -> Unit) {
            assertEquals(listOf("screen: ${hand.word(name)}"), ear.told(act).filter { it.startsWith("screen: ") })
            assertTrue("something in ${hand.word(name)} has no words", "(no words)" !in ear.screen())
        }
        hears(R.string.collect_drafts) { hand.press(R.string.collect_drafts) }
        hears(R.string.collect_outbox) { hand.press(R.string.collect_outbox) }
        hears(R.string.collect_sync_title) { hand.press(R.string.collect_line_sent) }
        hand.press(R.string.common_close)
        hears(R.string.collect_more) { hand.press(R.string.collect_more) }
        hears(R.string.collect_settings) { goTo(WorkPlace.Settings) }
        hears(R.string.collect_more) { hand.goBack() }
        hears(R.string.collect_about) { goTo(WorkPlace.About) }
        hears(R.string.collect_more) { hand.goBack() }
        hears(R.string.collect_leave) { goTo(WorkPlace.Leave) }
        hears(R.string.collect_more) { hand.goBack() }
        hears(R.string.collect_forms) { hand.goBack() }
        hears(R.string.android_pin_enter) { lock() }
        hears(R.string.collect_forms) { unlocks() }
    }

    @OptIn(ExperimentalTestApi::class)
    @Test
    fun `an app that cannot start says so`() = runComposeUiTest {
        var hasFailed by mutableStateOf(false)
        setContent { DsTheme { if (hasFailed) StartFailedPage("storage_full") {} else StartingPage() } }
        val ear = ScreenReader(mainClock, ::waitForIdle)
        assertEquals(listOf("screen: ${hand.word(R.string.collect_start_failed)}"), ear.told { hasFailed = true })
    }
}
