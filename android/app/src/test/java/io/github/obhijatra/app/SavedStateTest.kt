// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * What a screen puts into Android's saved state lies outside the encrypted store, in the clear. Tests that press
 * buttons see only the screens they go to, so this one reads the code of the whole app: whatever is saved is a yes or
 * no, or it stands in [looked] because somebody has made sure that no answer, name or search can be in it.
 */
class SavedStateTest {
    /** Which sheet or menu is open, how the list is sorted, how many rows of it are drawn, which camera is used. */
    private val looked = setOf(
        "UnlockScreen.kt: mutableStateOf<UnlockSheet?>(null)",
        "FormFiller.kt: mutableStateOf<Panel?>(null)",
        "SettingsScreen.kt: mutableStateOf<Choosing?>(null)",
        "DraftsScreen.kt: mutableStateOf(Order.CHANGED)",
        "EndPage.kt: mutableIntStateOf(FIRST)",
        "OutboxScreen.kt: mutableIntStateOf(30)",
        "LiveCamera.kt: mutableStateOf(front)",
        // Whether the boxes for a place are there, not what is in them.
        "PlaceControl.kt: mutableStateOf(answers.unread(question.id) != null)",
        // Which kinds of notices were closed.
        "Notices.kt: mutableStateOf(emptyList<String>())"
    )

    /** Tests of this module depend on all others, so they run again after a change anywhere. */
    private val sources = File("..").walkTopDown()
        .onEnter { it.name != "build" }
        .filter { it.extension == "kt" && "/src/main/" in it.invariantSeparatorsPath }
        .toList()

    private fun linesWith(what: Regex) = sources.flatMap { file ->
        file.readLines().filter { what.containsMatchIn(it) && !it.isAside() }.map { "${file.name}: ${it.trim()}" }
    }

    private fun String.isAside() = trimStart().run { startsWith("import ") || startsWith("*") || startsWith("//") }

    @Test
    fun `only what somebody has looked at is saved`() {
        assertTrue("all modules are read", sources.size > 200)
        val saved = linesWith(Regex("rememberSaveable(?!StateHolder)"))
        assertTrue("there is something to look at", saved.size > 20)
        val value = Regex("^([^:]+): .*rememberSaveable(?:\\(\\w+\\))? \\{ (.*) \\}$")
        val unknown = saved.map { line -> value.find(line)?.destructured?.let { (file, it) -> "$file: $it" } ?: line }
            .filterNot { it in looked || it.endsWith(": mutableStateOf(false)") }
        assertEquals("not looked at yet; `retain` what may come from an answer", emptyList<String>(), unknown)
    }

    @Test
    fun `no text field saves by itself what is typed`() =
        assertEquals(emptyList<String>(), linesWith(Regex("rememberTextFieldState|TextFieldState\\.Saver")))

    @Test
    fun `nothing else goes into the saved state`() {
        val other = Regex("SavedState(Handle|Provider|Registry)|onSaveInstanceState|rememberSerializable")
        val files = linesWith(other).map { it.substringBefore(':') }.toSet()
        // The model saves where the person is, as IDs: see MiddleOfAFormTest.
        assertEquals(setOf("MainModel.kt"), files)
    }
}
