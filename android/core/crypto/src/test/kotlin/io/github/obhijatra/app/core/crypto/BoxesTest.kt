// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.io.ByteArrayOutputStream
import java.io.ObjectOutputStream
import kotlin.concurrent.thread
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class BoxesTest {
    private val key = MemoryKey.random()

    private fun assertDamaged(key: MemoryKey, place: String, box: ByteArray) {
        assertThrows(DamagedException::class.java) { openBytes(key, place, box) }
    }

    @Test
    fun openOnlyInTheirOwnPlaceWithTheirOwnKey() {
        val value = json("""{"answer":42,"name":"রহিমা"}""")
        val box = lockJson(key, "here", value)
        assertEquals(value, openJson(key, "here", box))
        assertDamaged(key, "there", box)
        assertDamaged(key, "", box)
        assertDamaged(MemoryKey.random(), "here", box)
        assertDamaged(key, "here", box + 0)
    }

    @Test
    fun noticeEveryChangedBitAndEveryMissingEnd() {
        val box = lockBytes(key, "here", "four".utf8())
        assertEquals(12 + 4 + 16, box.size)
        for (bit in 0 until box.size * 8) {
            assertDamaged(
                key,
                "here",
                box.copyOf().also { it[bit / 8] = (it[bit / 8].toInt() xor (1 shl bit % 8)).toByte() }
            )
        }
        for (size in box.indices) assertDamaged(key, "here", box.copyOf(size))
    }

    @Test
    fun holdNothingAndAWholePiece() {
        for (size in listOf(0, 1, 1 shl 20)) {
            val plain = randomBytes(size)
            assertArrayEquals(plain, openBytes(key, "here", lockBytes(key, "here", plain)))
        }
    }

    @Test
    fun neverUseTheSameNonceTwice() {
        val nonces = List(2000) { hex(lockBytes(key, "here", ByteArray(1)).copyOf(12)) }
        assertEquals(2000, nonces.toSet().size)
    }

    @Test
    fun keepTextThatIsNotWhole() {
        val box = lockJson(key, "here", JsonPrimitive("a\ud83d"))
        assertEquals("a\ufffd", openJson(key, "here", box).asText())
    }

    @Test
    fun aKeyShowsNothingAndIsGoneOnceDestroyed() {
        val bytes = ByteArray(32) { 7 }
        val mine = MemoryKey.of(bytes)
        val box = lockBytes(mine, "here", ByteArray(3))
        assertEquals("MemoryKey", mine.toString())
        // Neither the array it was made from nor a copy it gave away is the key itself.
        bytes.fill(0)
        mine.encoded.fill(0)
        assertArrayEquals(ByteArray(32) { 7 }, mine.encoded)
        assertArrayEquals(ByteArray(3), openBytes(mine, "here", box))
        assertFalse(mine.isDestroyed)
        mine.destroy()
        mine.destroy()
        assertTrue(mine.isDestroyed)
        assertThrows(IllegalStateException::class.java) { mine.encoded }
        assertThrows(IllegalStateException::class.java) { lockBytes(mine, "here", ByteArray(3)) }
        assertThrows(IllegalArgumentException::class.java) { MemoryKey.of(ByteArray(31)) }
    }

    @Test
    fun aKeyIsNotWrittenByJavasOwnSerialisation() {
        val out = ByteArrayOutputStream()
        ObjectOutputStream(out).writeObject(MemoryKey.of(ByteArray(32) { 0x5a }))
        assertFalse("5a5a5a5a" in hex(out.toByteArray()))
    }

    @Test
    fun aKeyThatIsDestroyedWhileInUseIsGivenOutWholeOrNotAtAll() {
        val whole = ByteArray(32) { 7 }
        repeat(500) {
            val mine = MemoryKey.of(whole)
            val other = thread { mine.destroy() }
            while (true) assertArrayEquals(whole, runCatching { mine.encoded }.getOrNull() ?: break)
            other.join()
        }
    }
}
