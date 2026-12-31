// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ContentTest {
    private val sealed = Digest("b".repeat(64), 900)
    private val file = ContentFile("ছবি.jpg", "image/jpeg", "a".repeat(64), 5)
    private val nobody = JsonObject(emptyMap())

    private fun read(v: JsonObject, sealed: List<Digest>): Content? {
        val source = v["content"].asText() ?: try {
            text(fromBase64url(v.str("content_base64"))!!)
        } catch (_: CharacterCodingException) {
            return null
        }
        return readContent(source, sealed)
    }

    private fun digests(v: JsonObject) = v.all("sealed").map { Digest(it.str("sha256"), it["size"].asWhole()!!) }

    @Test
    fun acceptsTheGoodVectors() {
        val v = vectors("content.json")
        every(v.all("good"), 10) { good ->
            val read = read(good, digests(v))
            assertEquals(good.str("instance"), read?.instance)
            val files = (good["files"] as? JsonArray).orEmpty().map { it as JsonObject }.map {
                val (blob, from) = it["blob"].asText() to it["from"].asText()
                ContentFile(it.str("name"), it.str("type"), it.str("sha256"), it["size"].asWhole()!!, blob, from)
            }
            assertEquals(files, read?.files)
        }
    }

    @Test
    fun refusesTheBadVectors() {
        val v = vectors("content.json")
        every(v.all("bad"), 42) { assertRefused(read(it, digests(v))) }
    }

    @Test
    fun isWrittenSoThatAServerAcceptsIt() {
        val files = listOf(file.copy(blob = sealed.sha256), file.copy(name = "2.jpg", from = "uuid:earlier"))
        val source = writeContent("<a>\ud83d 😀 রহিমা</a>", files, json("""{"app":"android"}"""))
        val read = readContent(source, listOf(sealed))
        assertEquals("<a>\ufffd 😀 রহিমা</a>", read?.instance)
        assertEquals(files, read?.files)
        assertEquals(listOf("format", "instance", "files", "client"), parseStrictObject(source).keys.toList())
    }

    @Test
    fun refusesWhatIsNeitherOrBothANewAndAnEarlierFile() {
        val files = listOf(
            file,
            file.copy(blob = sealed.sha256, from = "uuid:earlier"),
            file.copy(blob = "c".repeat(64)),
            file.copy(blob = sealed.sha256, size = 900),
            file.copy(blob = sealed.sha256, size = -1),
            file.copy(blob = sealed.sha256, type = "image/jpeg\n"),
            file.copy(blob = sealed.sha256, sha256 = "a".repeat(64) + "\n")
        )
        for (wrong in files) {
            assertNull(
                wrong.toString(),
                readContent(writeContent("<a/>", listOf(wrong), nobody), listOf(sealed))
            )
        }
        assertNotNull(
            readContent(writeContent("<a/>", listOf(file.copy(blob = sealed.sha256)), nobody), listOf(sealed))
        )
        val twice = listOf(file.copy(name = "A.jpg", from = "uuid:1"), file.copy(name = "a.JPG", from = "uuid:1"))
        assertNull(readContent(writeContent("<a/>", twice, nobody), emptyList()))
    }

    @Test
    fun namesTypesWithoutTheirParameters() {
        val types = mapOf(
            "image/jpeg" to "image/jpeg",
            "audio/webm;codecs=opus" to "audio/webm",
            "Text/CSV; charset=utf-8" to "text/csv",
            "" to "",
            "jpeg" to "",
            "*/*" to "",
            "image/jpeg\r\nX: 1" to ""
        )
        for ((type, plain) in types) assertEquals(type, plain, plainType(type))
    }

    @Test
    fun knowsWhatCanBeAFileName() {
        for (name in listOf("1.jpg", "ছবি ১.jpg", "😀".repeat(200), "a..b")) assertTrue(name, isFileName(name))
        val wrong = listOf(
            "", ".", "..", ".a", "a/b", "a\\b", "a\u0000", "a\nb", "a\u0085", "a\u007f", "a\ud83d", "a".repeat(201),
            "😀".repeat(201)
        )
        for (name in wrong) assertFalse(name, isFileName(name))
    }
}
