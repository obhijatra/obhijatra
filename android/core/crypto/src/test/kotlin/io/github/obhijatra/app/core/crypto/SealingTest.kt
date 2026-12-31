// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import kage.Age
import kage.crypto.mlkem.MlKem768X25519Identity
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Opens a sealed file as the server or a key holder would; the app itself never opens one. The library also
 * takes the form with a frame of text around it, which is not a file of the contract.
 */
fun openSealed(identity: String, sealed: ByteArray): ByteArray {
    val start = "age-encryption.org/v1\n".toByteArray()
    require(sealed.copyOf(start.size).contentEquals(start)) { "not a sealed file" }
    val out = ByteArrayOutputStream()
    Age.decryptStream(listOf(MlKem768X25519Identity.decode(identity)), sealed.inputStream(), out)
    return out.toByteArray()
}

class SealingTest {
    private val identity = MlKem768X25519Identity.new()
    private val recipient = identity.recipient().encodeToString()

    private fun open(identity: MlKem768X25519Identity, sealed: ByteArray) =
        openSealed(identity.encodeToString(), sealed)

    @Test
    fun opensAgainWhateverItsSize() {
        val sizes = listOf(0, 1, 65_535, 65_536, 65_537, 131_072, 3_000_001)
        for (size in sizes) {
            val plain = ByteArray(size) { (it % 251).toByte() }
            val out = ByteArrayOutputStream()
            val result = seal(listOf(recipient), plain.inputStream(), out)
            val sealed = out.toByteArray()
            assertEquals(Digest(sha256(plain), size.toLong()), result.plain)
            assertEquals(Digest(sha256(sealed), sealed.size.toLong()), result.sealed)
            assertArrayEquals("$size bytes", plain, open(identity, sealed))
        }
    }

    @Test
    fun readsFromAStreamThatGivesOddPieces() {
        val plain = randomBytes(200_000)
        val slow = object : InputStream() {
            private val all = plain.inputStream()

            override fun read() = all.read()

            override fun read(to: ByteArray, offset: Int, length: Int) = all.read(to, offset, minOf(length, 777))
        }
        val out = ByteArrayOutputStream()
        assertEquals(200_000L, seal(listOf(recipient), slow, out).plain.size)
        assertArrayEquals(plain, open(identity, out.toByteArray()))
    }

    @Test
    fun opensTheGoodVectors() {
        val v = vectors("age.json")
        every(v.all("good"), 5) { good ->
            // Compared by hash: a test runner that prints two long texts takes for ever.
            val wanted = good["text"].asText().orEmpty().repeat(good["times"].asWhole()?.toInt() ?: 1)
            assertEquals(sha256(wanted), sha256(openVector(v, good)))
        }
    }

    @Test
    fun refusesTheBadVectors() {
        val v = vectors("age.json")
        every(v.all("bad"), 16) { bad -> assertRefused(runCatching { openVector(v, bad) }.getOrNull()) }
    }

    private fun openVector(all: JsonObject, one: JsonObject) =
        openSealed(all.str("identity"), checkNotNull(fromBase64url(one.str("sealed"))))

    @Test
    fun sealsToTheRecipientOfTheVectors() {
        val v = vectors("age.json")
        val sealed = seal(listOf(v.str("recipient")), "hello".utf8())
        assertEquals("hello", text(openSealed(v.str("identity"), sealed)))
    }

    @Test
    fun sealsToEveryRecipientAndToNobodyElse() {
        val other = MlKem768X25519Identity.new()
        val sealed = seal(listOf(recipient, other.recipient().encodeToString()), "hello".utf8())
        for (one in listOf(identity, other)) assertEquals("hello", text(open(one, sealed)))
        assertTrue(runCatching { open(MlKem768X25519Identity.new(), sealed) }.isFailure)
    }

    @Test
    fun sealsTheSameFileDifferentlyEveryTime() {
        val (a, b) = List(2) { seal(listOf(recipient), "hello".utf8()) }
        assertEquals(a.size, b.size)
        assertFalse(a.contentEquals(b))
    }

    @Test
    fun aSealedFileThatWasTouchedDoesNotOpen() {
        val sealed = seal(listOf(recipient), randomBytes(70_000))
        for (at in listOf(0, 30, 200, 1500, sealed.size - 70_000, sealed.size - 1)) {
            val changed = sealed.copyOf().also { it[at] = (it[at].toInt() xor 1).toByte() }
            assertTrue("byte $at", runCatching { open(identity, changed) }.isFailure)
            assertTrue("until $at", runCatching { open(identity, sealed.copyOf(at)) }.isFailure)
        }
    }

    @Test
    fun refusesRecipientsThatAreNotHybrid() {
        val older = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"
        val changed = recipient.dropLast(1) + if (recipient.last() == 'q') 'p' else 'q'
        val wrong = listOf("", "age1pq1", older, recipient.uppercase(), recipient.dropLast(1), "$recipient ", changed)
        for (one in wrong) {
            assertFalse(one, isRecipient(one))
            assertThrows(one, IllegalArgumentException::class.java) { seal(listOf(recipient, one), ByteArray(1)) }
        }
        assertTrue(isRecipient(recipient))
        assertThrows(IllegalArgumentException::class.java) { seal(emptyList(), ByteArray(1)) }
    }

    @Test
    fun leavesTheStreamsOpenForTheirOwner() {
        var closed = false
        val source = object : ByteArrayInputStream(ByteArray(10)) {
            override fun close() {
                closed = true
            }
        }
        val sink = object : ByteArrayOutputStream() {
            override fun close() {
                closed = true
            }
        }
        seal(listOf(recipient), source, sink)
        assertFalse(closed)
    }

    @Test
    fun passesOnAFailureToWriteAndNeverEndsTheFile() {
        val written = ByteArrayOutputStream()
        val full = object : OutputStream() {
            private var isFull = false

            override fun write(byte: Int) = write(byteArrayOf(byte.toByte()), 0, 1)

            override fun write(bytes: ByteArray, offset: Int, length: Int) {
                // Full once, and room again afterwards.
                if (!isFull && written.size() + length > 100_000) {
                    isFull = true
                    throw IOException("full")
                }
                written.write(bytes, offset, length)
            }
        }
        val error =
            assertThrows(IOException::class.java) { seal(listOf(recipient), randomBytes(300_000).inputStream(), full) }
        assertEquals("full", error.message)
        assertTrue(runCatching { open(identity, written.toByteArray()) }.isFailure)
    }

    @Test
    fun passesOnAFailureToReadAndNeverEndsTheFile() {
        val broken = object : InputStream() {
            private var left = 3

            override fun read(): Int = throw IOException("unreadable")

            override fun read(to: ByteArray, offset: Int, length: Int): Int =
                if (left-- > 0) length else throw IOException("unreadable")
        }
        val out = ByteArrayOutputStream()
        val error = assertThrows(IOException::class.java) { seal(listOf(recipient), broken, out) }
        assertEquals("unreadable", error.message)
        assertTrue(runCatching { open(identity, out.toByteArray()) }.isFailure)
    }
}
