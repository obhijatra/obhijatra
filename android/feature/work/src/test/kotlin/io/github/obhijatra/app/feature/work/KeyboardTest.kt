// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.designsystem.testing.Keyboard
import io.github.obhijatra.app.core.strings.Language
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The screens in the hands of somebody with a keyboard alone, on the smallest phone with the largest letters. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "bn-rBD-w320dp-h470dp-xhdpi", fontScale = 2f)
class KeyboardTest {
    private fun allCanBeReached(content: @Composable () -> Unit) = runComposeUiTest {
        setContent { DsTheme { CompositionLocalProvider(LocalClock provides { NOW }, content = content) } }
        assertEquals(emptyList<String>(), Keyboard(this, ::waitForIdle).missed())
    }

    @Test
    fun `everything in the outbox can be reached`() {
        val sending = Sending(Connection.FAIR, true, 1, unsent = 3, attention = 1, lastSync = NOW - MINUTE)
        allCanBeReached { OutboxScreen(Loaded.Here(outbox(records())), frame(sending), FrameActions()) }
    }

    @Test
    fun `everything among the forms, the drafts and the settings can be reached`() {
        allCanBeReached { FormsScreen(home(), frame(WAITING, SendNow()), FrameActions()) }
        allCanBeReached {
            DraftsScreen(DraftsState(Loaded.Here(manyDrafts())), frame(), FrameActions(), DraftsActions())
        }
        allCanBeReached { SettingsScreen(SettingsState(Language.BANGLA), SettingsActions()) }
    }
}
