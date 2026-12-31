// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.text

import java.io.File
import java.text.Normalizer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

class SpellingTest {
    private class Example(val name: String, val typed: String, val kept: String)

    /** From the contracts folder that OBHIJATRA_CONTRACTS names, or else from the repository. */
    private fun examples(): List<Example> {
        val named = System.getProperty("OBHIJATRA_CONTRACTS")
        val file = File(named ?: "../../../contracts", "vectors/spelling.json")
        if (named == null) assumeTrue("${file.name} is not in this repository yet", file.exists())
        return Json.parseToJsonElement(file.readText()).jsonObject.getValue("text").jsonArray.map { example ->
            val words = example.jsonObject.mapValues { it.value.jsonPrimitive.content }
            Example(words.getValue("name"), words.getValue("typed"), words.getValue("kept"))
        }
    }

    private fun codes(text: String) = text.map { "%04x".format(it.code) }

    @Test
    fun `text is kept as the contract says, and stays so`() {
        val examples = examples()
        assertTrue("only ${examples.size} examples", examples.size >= 28)
        for (example in examples) {
            assertEquals(example.name, codes(example.kept), codes(composed(example.typed)))
            assertEquals(example.name, codes(example.kept), codes(composed(example.kept)))
        }
    }

    @Test
    fun `a letter with a dot is one sign, whichever way it was typed`() {
        assertEquals("ব\u09DC রা\u09DFনা", composed("ব\u09A1\u09BC রা\u09AF\u09BCনা"))
        assertEquals("ব\u09DC রা\u09DFনা", composed("ব\u09DC রা\u09DFনা"))
        // The dot of another script makes no letter of this one, and half a sign beyond the first 65,536 is none.
        assertEquals("\u09A1\u093C", composed("\u09A1\u093C"))
        assertEquals("\uD83D\uDE00\u09BC", composed("\uD83D\uDE00\u09BC"))
    }

    @Test
    fun `what needs nothing is not copied`() {
        val code = "HH-2026/0017 \"São\""
        assertSame(code, composed(code))
        assertSame(code, withDotsApart(code))
    }

    @Test
    fun `in the order of the alphabet a letter with a dot stands beside the one without`() {
        val words = listOf("\u09DCব", "\u09B9ব", "\u09A2ব", "\u09A1ব")
        assertEquals(listOf("\u09A1ব", "\u09DCব", "\u09A2ব", "\u09B9ব"), words.sortedBy(::withDotsApart))
        assertEquals(
            Normalizer.normalize("\u09DC\u09DF e\u0301", Normalizer.Form.NFC),
            withDotsApart("\u09DC\u09DF e\u0301")
        )
    }

    @Test
    fun `a search finds a word whichever way it was typed, and by its beginning`() {
        val name = forSearch("ব\u09DC বা\u09DCি, RAYNA")
        assertTrue(forSearch("ব\u09A1\u09BC") in name)
        assertTrue(forSearch("ব\u09A1") in name)
        assertTrue(forSearch("Rayna") in name)
    }
}
