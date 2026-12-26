// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.stability

import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

class StabilityTest {
    @Test
    fun judgesEveryPublishedVectorAsAllPlatformsDo() {
        val cases = vectors("stability.json").getValue("cases").jsonArray.map { it.jsonObject }
        assertTrue("only ${cases.size} cases", cases.size >= 60)
        val wrong = cases.mapNotNull { case ->
            val wanted = case.text("result")
            val got = judge(samples(case.getValue("input").jsonObject)).name.lowercase()
            if (got == wanted) null else "${case.text("name")}: $got instead of $wanted"
        }
        assertEquals(emptyList<String>(), wrong)
    }

    @Test
    fun speedFollowsTheFormulaOfTheContract() {
        fun transfer(ago: Long, ms: Long) = Transfer(1000 - ago, 1_000_000, ms)
        val transfers = listOf(transfer(3, 8000), transfer(2, 4000), transfer(1, 2000))
        assertEquals(0.5 * (0.5 * 1000 + 0.5 * 2000) + 0.5 * 4000, speedOf(transfers, 1000), 0.0)
        assertEquals(0.0, speedOf(emptyList(), 1000), 0.0)
    }

    private fun samples(input: JsonObject) = Samples(
        now = input.number("now"),
        osOffline = input.flag("os_offline"),
        previous = Connection.valueOf(input.text("previous").uppercase()),
        probes = input.each("probes") { Probe(it.number("at"), it.flag("ok"), it.number("rtt")) },
        requests = input.each("requests") { RequestSample(it.number("at"), it.flag("ok")) },
        transfers = input.each("transfers") { Transfer(it.number("at"), it.number("bytes"), it.number("ms")) }
    )

    private fun <T> JsonObject.each(name: String, read: (JsonObject) -> T) =
        getValue(name).jsonArray.map { read(it.jsonObject) }

    private fun JsonObject.text(name: String) = getValue(name).jsonPrimitive.content

    private fun JsonObject.number(name: String) = getValue(name).jsonPrimitive.long

    private fun JsonObject.flag(name: String) = getValue(name).jsonPrimitive.boolean

    /**
     * Reads a file of test vectors: from the contracts folder that OBHIJATRA_CONTRACTS names, where it must
     * be, or else from this repository, which does not have all of them yet.
     */
    private fun vectors(name: String): JsonObject {
        val named = System.getenv("OBHIJATRA_CONTRACTS")
        val contracts = named?.let(::File) ?: generateSequence(File("").absoluteFile) { it.parentFile }
            .map { it.resolve("contracts") }.first { it.resolve("stability-v1.md").exists() }
        val file = contracts.resolve("vectors/$name")
        if (named == null) assumeTrue("vectors/$name is not in this repository yet", file.exists())
        return Json.parseToJsonElement(file.readText()).jsonObject
    }
}
