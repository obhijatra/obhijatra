// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.testing.faultsForEveryone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The checker itself: it has to find each fault, and nothing where there is none. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "w360dp-h800dp-xhdpi")
class FitForEveryoneTest {
    private fun faults(mayBreak: (String) -> Boolean = { false }, content: @Composable () -> Unit): List<String> {
        var found = emptyList<String>()
        runComposeUiTest {
            setContent { DsTheme(content = content) }
            found = faultsForEveryone(mayBreak)
        }
        return found
    }

    private fun assertFault(expected: String, content: @Composable () -> Unit) {
        val found = faults(content = content)
        assertTrue("$expected not in $found", found.any { expected in it })
    }

    @Test
    fun aSmallTargetIsAFault() {
        assertFault("\"Go\" is 40 by 48 dp") {
            Box(Modifier.width(40.dp).height(48.dp).clickable {}) { Text("Go") }
        }
    }

    @Test
    fun marginsDoNotMakeATargetLarger() = assertFault("is 24 by 24 dp") {
        Box(Modifier.size(48.dp).padding(12.dp).clickable {}) { Text("a") }
    }

    @Test
    fun aButtonWithoutWordsIsAFault() = assertFault("has no words for a screen reader") {
        Box(Modifier.size(48.dp).clickable {}) { DsIcon(DsIcons.Close) }
    }

    @Test
    fun textThatDoesNotFitIsAFault() {
        assertFault("does not fit") { Text("Several words that need more lines than one", Modifier.size(80.dp, 20.dp)) }
        assertFault("does not fit") {
            Text(
                "A name that ends in three dots",
                Modifier.width(80.dp),
                overflow = TextOverflow.Ellipsis,
                maxLines = 1
            )
        }
    }

    @Test
    fun textOutsideTheScreenIsAFault() = assertFault("is cut off") {
        Box(Modifier.fillMaxSize()) { Text("Half of this is gone", Modifier.offset(x = 300.dp)) }
    }

    @Test
    fun aBrokenWordIsAFault() {
        assertFault("inside the word \"Questionnaires\"") { Text("Questionnaires", Modifier.width(60.dp)) }
        assertFault("is broken inside") { Text("প্রশ্নমালাগুলোর", Modifier.width(50.dp)) }
    }

    @Test
    fun anAddressMayBreak() {
        val address = "forms.example.org/a7f3c9e2b14d58"
        assertEquals(emptyList<String>(), faults({ it == address }) { Text(address, Modifier.width(90.dp)) })
    }

    @Test
    fun scrolledTextIsNotCutOff() = assertEquals(
        emptyList<String>(),
        faults {
            Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
                repeat(60) { Text("Line $it") }
            }
        }
    )
}
