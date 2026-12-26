// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import io.github.obhijatra.app.core.crypto.asText
import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue

/**
 * Reads a file of published vectors: from the contracts folder that OBHIJATRA_CONTRACTS names, where none may be
 * missing, or else from the repository, which does not have all of them yet.
 */
fun vectors(name: String): JsonObject {
    val named = System.getProperty("OBHIJATRA_CONTRACTS")
    val file = File(named ?: "../../../contracts", "vectors/$name")
    if (named == null) assumeTrue("vectors/$name is not in this repository yet", file.exists())
    return Json.parseToJsonElement(file.readText()) as JsonObject
}

fun JsonObject.obj(name: String): JsonObject = getValue(name) as JsonObject

fun JsonObject.str(name: String): String = checkNotNull(this[name].asText()) { "$name is not text" }

fun JsonObject.objects(name: String): List<JsonObject> = (getValue(name) as JsonArray).map { it as JsonObject }

/** Runs [check] on every vector and then says which of them went wrong, by name. */
fun every(vectors: List<JsonObject>, atLeast: Int, check: (JsonObject) -> Unit) {
    assertTrue("only ${vectors.size} vectors", vectors.size >= atLeast)
    val wrong = vectors.mapNotNull { v -> runCatching { check(v) }.exceptionOrNull()?.let { "${v.str("name")}: $it" } }
    assertEquals(emptyList<String>(), wrong)
}
