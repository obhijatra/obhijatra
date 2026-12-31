// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.testing.ScreenReader
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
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

    @Test
    fun whatOpensInFrontSaysItsName() = runComposeUiTest {
        var front by mutableStateOf("")
        setContent {
            DsTheme {
                if (front == "sheet") DsSheet("Choose a date", {}) { Text("Today") }
                if (front == "dialog") DsDialog("Delete this record?", "Delete", {}, {})
            }
        }
        val ear = ScreenReader(mainClock, ::waitForIdle)
        assertEquals(listOf("screen: Choose a date"), ear.told { front = "sheet" })
        assertEquals(listOf("screen: Delete this record?"), ear.told { front = "dialog" })
    }

    @Test
    fun whatIsSaidIsHeardAlsoFromOutsideTheScreen() = runComposeUiTest {
        var said by mutableStateOf("")
        setContent {
            DsTheme {
                Column(Modifier.size(200.dp).verticalScroll(rememberScrollState())) {
                    Box(Modifier.size(600.dp))
                    DsSaid(said)
                }
            }
        }
        val ear = ScreenReader(mainClock, ::waitForIdle)
        for (words in listOf("2 results", "1 result")) assertEquals(listOf("live: $words"), ear.told { said = words })
        assertEquals("it stays for those who come across it at once", listOf("1 result"), ear.screen())
        assertEquals(emptyList<String>(), ear.told { mainClock.advanceTimeBy(5_000) })
        assertEquals("but nobody comes across it later", emptyList<String>(), ear.screen())
        assertEquals(emptyList<String>(), ear.told { said = "" })
        assertEquals(listOf("live: 1 result"), ear.told { said = "1 result" })
    }

    @Test
    fun whatCanBeUndoneIsSaidWithItsWords() = runComposeUiTest {
        val state = SnackbarHostState()
        lateinit var scope: CoroutineScope
        setContent {
            scope = rememberCoroutineScope()
            DsTheme { DsSnackbars(state) }
        }
        val ear = ScreenReader(mainClock, ::waitForIdle)
        val told = ear.told { scope.launch { state.showSnackbar("Draft deleted", "Undo") } }
        assertEquals("$told", 1, told.count { "Draft deleted" in it })
    }
}
