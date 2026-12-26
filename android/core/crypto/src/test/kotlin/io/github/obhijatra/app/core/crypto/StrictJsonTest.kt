// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class StrictJsonTest {
    private fun refused(source: String): BadJsonException =
        assertThrows(source, BadJsonException::class.java) { parseStrictObject(source) }

    @Test
    fun refusesWhatTwoProgramsCouldReadDifferently() {
        listOf(
            """{"a":1,"a":2}""",
            """{"a":{"b":1,"b":1}}""",
            """{"a":[{"b":1,"b":1}]}""",
            """{"a":1,"\u0061":2}""",
            """{"":1,"":2}""",
            """{} {}""",
            """{}x""",
            "{}\u0000",
            "\ufeff{}",
            """{"a":"\ud83d"}""",
            """{"a":"\ude00\ud83d"}""",
            """{"\ud83d":1}""",
            "{\"a\":\"\ud83d\"}",
            "{\"a\":\"\\ud83d😀\"}",
            """{"a":"\ud83d\n\ude00"}""",
            "[]",
            "null",
            "\"a\"",
            "1",
            ""
        ).forEach(::refused)
    }

    @Test
    fun refusesWhatIsNotJsonThoughOthersTakeIt() {
        listOf(
            "{", "}", "{\"a\"", "{\"a\":", "{\"a\":1", "{\"a\":1,", "{\"a", "{\"a\\", "{\"a\\u00", "[1", " ",
            """{"a":1,}""",
            """{,}""",
            """{"a":[1,]}""",
            """{"a":[,]}""",
            """{"a":[1 2]}""",
            """{"a" 1}""",
            """{"a":1 "b":2}""",
            """{"a":[1}]""",
            """{a:1}""",
            """{'a':1}""",
            """{1:1}""",
            """{"a":b}""",
            """{"a":True}""",
            """{"a":nul}""",
            """{"a":truefalse}""",
            """{"a":undefined}""",
            """{"a":NaN}""",
            """{"a":Infinity}""",
            """{"a":-Infinity}""",
            """{"a":1}/**/""",
            "{\"a\":1}//",
            "{\u00a0}",
            "{\u000b}",
            "{\"a\":\"\n\"}",
            "{\"a\":\"\t\"}",
            "{\"a\":\"\\\u0001\"}",
            """{"a":"\x41"}""",
            """{"a":"\'"}""",
            """{"a":"\U0041"}""",
            """{"a":"\u004"}""",
            """{"a":"\u004g"}""",
            """{"a":"\u００41"}"""
        ).forEach(::refused)
    }

    @Test
    fun refusesNumbersThatAreNotWrittenAsJsonDoes() {
        val wrong =
            listOf("01", "-01", "+1", ".5", "5.", "-", "1e", "1e+", "1.e1", "0x10", "1f", "1d", "1_000", "१", "--1")
        for (number in wrong) refused("""{"a":$number}""")
    }

    @Test
    fun keepsNumbersAsTheyAreWritten() {
        val numbers = listOf("0", "-0", "1798262400000", "0.10", "1e5", "1E+5", "-1.5e-7", "1e999", "9".repeat(400))
        for (number in numbers) {
            assertEquals("""{"a":$number}""", parseStrictObject("""{ "a" : $number }""").toString())
        }
        assertEquals(buildJsonObject { put("a", 5) }, parseStrictObject("""{"a":5}"""))
    }

    @Test
    fun acceptsBracketsAndQuotesInsideTextAndTheSameNameInDifferentObjects() {
        val source = """{"a":{"b":1},"c":[{"b":2},{"b":3}],"d":"{\"b\":1,\"b\":2}",""" +
            """"e":"\\\"","f":["b","b"],"A":[],"g":{}}"""
        assertEquals(Json.parseToJsonElement(source), parseStrictObject(source))
        assertEquals(source, parseStrictObject(source).toString())
        assertEquals(source, parseStrictObject("\r\n\t $source ").toString())
    }

    @Test
    fun readsEveryKindOfValueAndEscape() {
        val read =
            parseStrictObject(
                """{"t":true,"f":false,"n":null,"s":"\"\\\/\b\f\n\r\t\u0995\u00E9","p":"\ud83d\ude00\\ud83d"}"""
            )
        assertEquals(JsonPrimitive(true), read["t"])
        assertEquals(JsonPrimitive(false), read["f"])
        assertEquals(JsonNull, read["n"])
        assertEquals("\"\\/\b\u000c\n\r\tকé", read["s"].asText())
        assertEquals("😀\\ud83d", read["p"].asText())
        assertEquals("রহিমা \u2028\u007f", parseStrict("\"রহিমা \u2028\u007f\"").asText())
    }

    @Test
    fun countsLevels() {
        parseStrictObject("{\"a\":".repeat(64) + "1" + "}".repeat(64))
        refused("{\"a\":".repeat(65) + "1" + "}".repeat(65))
        parseStrictObject("{\"a\":" + "[".repeat(63) + "]".repeat(63) + "}")
        refused("{\"a\":" + "[".repeat(64) + "]".repeat(64) + "}")
        refused("{\"a\":" + "[".repeat(1_000_000))
        // Only what is open at the same time counts.
        parseStrictObject("""{"a":[${"[[]],".repeat(100)}[]]}""")
    }

    @Test
    fun readsBytesOnlyIfTheyAreUtf8() {
        assertEquals("রহিমা", parseStrictObject("""{"a":"রহিমা"}""".toByteArray())["a"].asText())
        for (bytes in listOf("7b2261223a22ff227d", "7b2261223a22eda0bd227d", "efbbbf7b7d", "7b007d00")) {
            assertThrows(bytes, BadJsonException::class.java) { parseStrictObject(unhex(bytes)) }
        }
        assertThrows(BadJsonException::class.java) { parseStrictObject("{}".toByteArray(Charsets.UTF_16)) }
    }

    @Test
    fun saysWhatIsWrongWithoutRepeatingTheText() {
        assertFalse("Rina" in refused("""{"name":"Rina","name":"Rina"}""").message.orEmpty())
        assertTrue("twice" in refused("""{"name":"Rina","name":"Rina"}""").message.orEmpty())
    }

    @Test
    fun tellsTextFromNumbers() {
        val read = parseStrictObject("""{"a":"5","b":5,"c":null,"d":true,"e":[],"f":"null"}""")
        assertEquals(listOf("5", null, null, null, null, "null"), read.values.map { it.asText() })
        assertEquals(listOf(null, 5L, null, null, null, null), read.values.map { it.asWhole() })
        assertNull(read["missing"].asText())
        assertNull(read["missing"].asWhole())
    }

    @Test
    fun readsWholeNumbersThatEveryPlatformReadsTheSame() {
        val good =
            mapOf(
                "0" to 0L,
                "-0" to 0L,
                "5.0" to 5L,
                "5e2" to 500L,
                "-7" to -7L,
                "9007199254740991" to 9007199254740991
            )
        for ((text, number) in good) assertEquals(text, number, parseStrict(text).asWhole())
        for (text in listOf("5.5", "9007199254740992", "-9007199254740992", "1e999999999", "9".repeat(5000), "1e-3")) {
            assertNull(text, parseStrict(text).asWhole())
        }
        assertEquals(1798262400000, JsonPrimitive(1798262400000).asWhole())
    }
}
