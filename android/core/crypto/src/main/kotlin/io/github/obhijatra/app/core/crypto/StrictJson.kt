// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlin.math.abs
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.JsonUnquotedLiteral

/** How many objects and lists may be inside one another, the outermost one included. */
private const val MAX_DEPTH = 64

/** The largest whole number up to which every one can be told from its neighbours in a double. */
private const val MAX_WHOLE = (1L shl 53) - 1

/** Says what is wrong and where, never what the text says. */
class BadJsonException(reason: String, cause: Throwable? = null) : IllegalArgumentException(reason, cause)

/**
 * Reads text that must be exactly one JSON object in which no name is used twice at any level. Two
 * programs that read a repeated name differently could otherwise be told two different things by one
 * signed message. Half a surrogate pair is refused too: it is not text. kotlinx.serialization's own reader
 * accepts all of that, so everything that comes from outside goes through here. Throws [BadJsonException].
 */
fun parseStrictObject(source: String): JsonObject =
    parseStrict(source) as? JsonObject ?: throw BadJsonException("not an object")

/** The same for bytes, which must be UTF-8 without a byte-order mark. */
fun parseStrictObject(source: ByteArray): JsonObject = try {
    parseStrictObject(text(source))
} catch (e: CharacterCodingException) {
    throw BadJsonException("not UTF-8", e)
}

/** Reads any single JSON value by the same rules. */
fun parseStrict(source: String): JsonElement = StrictReader(source).document()

/** The text of a JSON string; null for everything else, also for a number. */
fun JsonElement?.asText(): String? = (this as? JsonPrimitive)?.takeIf { it.isString }?.content

/** A whole number that every platform reads as the same number; 5.0 and 5e0 are 5, as in the web app. */
fun JsonElement?.asWhole(): Long? {
    val number = (this as? JsonPrimitive)?.takeIf { !it.isString }?.content?.toDoubleOrNull() ?: return null
    return number.toLong().takeIf { abs(number) <= MAX_WHOLE && number % 1 == 0.0 }
}

private class StrictReader(private val source: String) {
    private var at = 0
    private var depth = 0

    fun document(): JsonElement {
        skipSpace()
        val value = value()
        skipSpace()
        if (at != source.length) fail("something after the end")
        return value
    }

    /** Begins at the first character of the value and ends after its last. */
    private fun value(): JsonElement = when (here()) {
        '{' -> obj()
        '[' -> list()
        '"' -> JsonPrimitive(string())
        't' -> word("true", JsonPrimitive(true))
        'f' -> word("false", JsonPrimitive(false))
        'n' -> word("null", JsonNull)
        else -> number()
    }

    private fun obj(): JsonObject {
        val entries = LinkedHashMap<String, JsonElement>()
        items('}') {
            if (here() != '"') fail("a name is missing")
            val name = string()
            if (name in entries) fail("a name is used twice")
            skipSpace()
            take(':')
            skipSpace()
            entries[name] = value()
        }
        return JsonObject(entries)
    }

    private fun list(): JsonArray {
        val values = ArrayList<JsonElement>()
        items(']') { values += value() }
        return JsonArray(values)
    }

    private inline fun items(end: Char, item: () -> Unit) {
        if (++depth > MAX_DEPTH) fail("nested too deeply")
        at++
        skipSpace()
        if (here() != end) {
            item()
            skipSpace()
            while (here() != end) {
                take(',')
                skipSpace()
                item()
                skipSpace()
            }
        }
        at++
        depth--
    }

    private fun word(word: String, value: JsonPrimitive): JsonPrimitive {
        if (!source.startsWith(word, at)) fail("not JSON")
        at += word.length
        return value
    }

    /** Keeps the number as it is written, so that nothing is rounded here. */
    @OptIn(ExperimentalSerializationApi::class)
    private fun number(): JsonPrimitive {
        val start = at
        if (here() == '-') at++
        if (here() == '0') at++ else digits()
        if (here() == '.') {
            at++
            digits()
        }
        if (here() == 'e' || here() == 'E') {
            at++
            if (here() == '+' || here() == '-') at++
            digits()
        }
        return JsonUnquotedLiteral(source.substring(start, at))
    }

    private fun digits() {
        if (here() !in '0'..'9') fail("not JSON")
        while (here() in '0'..'9') at++
    }

    private fun string(): String {
        val start = ++at
        while (here() != '"' && here() != '\\' && here() >= ' ') at++
        val text = if (here() == '"') source.substring(start, at) else withEscapes(start)
        at++
        if (!isWholeText(text)) fail("half a character")
        return text
    }

    private fun withEscapes(start: Int): String = buildString {
        append(source, start, at)
        while (here() != '"') {
            val c = here()
            if (c < ' ') fail("text without an end")
            at++
            append(if (c == '\\') escape() else c)
        }
    }

    private fun escape(): Char {
        val c = here()
        at++
        return when (c) {
            '"', '\\', '/' -> c
            'b' -> '\b'
            'f' -> '\u000c'
            'n' -> '\n'
            'r' -> '\r'
            't' -> '\t'
            'u' -> unicode()
            else -> fail("unknown escape")
        }
    }

    private fun unicode(): Char {
        var code = 0
        repeat(4) {
            val digit = "0123456789abcdef".indexOf(here().lowercaseChar())
            if (digit < 0) fail("unknown escape")
            code = code * 16 + digit
            at++
        }
        return code.toChar()
    }

    /** The character here; at the end a zero character, which is allowed nowhere in JSON. */
    private fun here(): Char = if (at < source.length) source[at] else '\u0000'

    private fun take(c: Char) {
        if (here() != c) fail("not JSON")
        at++
    }

    private fun skipSpace() {
        while (here() == ' ' || here() == '\n' || here() == '\r' || here() == '\t') at++
    }

    private fun fail(reason: String): Nothing = throw BadJsonException("$reason, at $at")
}
