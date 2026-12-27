// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.core.designsystem.testing.ScreenReader
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** What somebody hears who does not see that something has changed. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class ScreenReaderTest {
    private var place by mutableStateOf("Forms")

    @Test
    fun anotherScreenSaysItsName() = runComposeUiTest {
        setContent {
            DsTheme {
                when (place) {
                    "Forms" -> DsScreen({ DsTopBar("Forms") }) { Text("Wells") }
                    "Outbox" -> DsScreen({ DsTopBar("Outbox") }) { Text("Nothing waits") }
                    else -> DsScreen({ DsTopBar("Step 4 of 4", screen = place) }) { Text(place) }
                }
            }
        }
        val ear = ScreenReader(mainClock, ::waitForIdle)
        assertEquals(listOf("screen: Outbox"), ear.told { place = "Outbox" })
        assertEquals(listOf("screen: Your new PIN"), ear.told { place = "Your new PIN" })
        // The same screen, which asks for something else now.
        assertEquals(listOf("screen: The PIN once more"), ear.told { place = "The PIN once more" })
        assertEquals(emptyList<String>(), ear.told { })
    }
}
