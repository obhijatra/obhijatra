// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import javax.crypto.spec.SecretKeySpec
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DataKeyTest {
    private val secret = ByteArray(32) { it.toByte() }
    private val salt = ByteArray(16) { (0xa0 + it).toByte() }
    private val factor = SecretKeySpec("a made-up key of this very phone".utf8(), "HmacSHA256")
    private val answer = hmacSha256(factor, secret)
    private val dataKey = ByteArray(32) { (0xff - it).toByte() }

    @Test
    fun opensAKeyThatOtherSoftwareWrapped() {
        // Made with the steps of the web app's vault/pin.ts in Node's WebCrypto, with a nonce of 0x50, 0x51, …
        val box = unhex(
            "505152535455565758595a5b22bf35754a3b59a435cf2907645395d59c4b7fb83f73d8bf0507ba9fb0afc2ec235ae17e98619ed9" +
                "bae00113eef1f065"
        )
        assertEquals("867695d00abde824b9fcab22bae622d5bb2fefcac49677e0db719876eb14877b", hex(answer))
        assertArrayEquals(dataKey, unwrapDataKey(box, "person-1", secret, answer, salt)?.encoded)
    }

    @Test
    fun opensOnlyWithThePinThePhoneTheSaltAndThePersonItWasWrappedFor() {
        val box = wrapDataKey(MemoryKey.of(dataKey), "person-1", secret, answer, salt)
        assertArrayEquals(dataKey, unwrapDataKey(box, "person-1", secret, answer, salt)?.encoded)
        val wrong = ByteArray(32) { 9 }
        assertNull(unwrapDataKey(box, "person-1", wrong, answer, salt))
        assertNull(unwrapDataKey(box, "person-1", secret, wrong, salt))
        assertNull(unwrapDataKey(box, "person-1", secret, answer, ByteArray(16)))
        assertNull(unwrapDataKey(box, "person-2", secret, answer, salt))
        assertNull(unwrapDataKey(box.copyOf(20), "person-1", secret, answer, salt))
    }

    @Test
    fun aKeyCanBeWrappedAgainForAnotherPin() {
        val key = MemoryKey.random()
        val first = wrapDataKey(key, "person-1", secret, answer, salt)
        val again = checkNotNull(unwrapDataKey(first, "person-1", secret, answer, salt))
        val newSecret = randomBytes(32)
        val newAnswer = hmacSha256(factor, newSecret)
        val second = wrapDataKey(again, "person-1", newSecret, newAnswer, salt)
        assertNotEquals(hex(first), hex(second))
        assertArrayEquals(key.encoded, unwrapDataKey(second, "person-1", newSecret, newAnswer, salt)?.encoded)
        assertNull(unwrapDataKey(second, "person-1", secret, answer, salt))
    }
}
