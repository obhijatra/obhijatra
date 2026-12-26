// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import io.github.obhijatra.app.core.crypto.SigningKey
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.math.BigInteger
import java.security.AlgorithmParameters
import java.security.KeyFactory
import java.security.Signature
import java.security.spec.ECGenParameterSpec
import java.security.spec.ECParameterSpec
import java.security.spec.ECPoint
import java.security.spec.ECPublicKeySpec
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/** What keys and wrapped keys must do: on a PC with a stand-in for the key store, on a phone with the real one. */
abstract class KeysContract {
    protected val context: Context = ApplicationProvider.getApplicationContext()

    /** A new object, as after a restart of the app. */
    internal open fun keys(prefix: String = OURS) = AndroidKeys(context, KeyStoreEntries(prefix))

    private fun wrap() = KeyStoreWrap(KeyStoreEntries(WRAPS))

    @Test
    fun aSignatureVerifiesAlsoAfterARestart() {
        val made = keys().createSigningKey("a/sign")
        val again = checkNotNull(keys().signingKey("a/sign"))
        assertArrayEquals(made.x, again.x)
        assertArrayEquals(made.y, again.y)
        // Often enough to meet numbers that begin with zeros.
        repeat(300) {
            val message = "message $it".toByteArray()
            val signature = again.sign(message)
            assertTrue(verifies(made, message, signature))
            assertFalse(verifies(made, message + 1, signature))
        }
    }

    @Test
    fun aNameHoldsOneKey() {
        val keys = keys()
        val first = keys.createSigningKey("k")
        val second = keys.createSigningKey("k")
        assertFalse(first.x.contentEquals(second.x))
        assertArrayEquals(second.x, keys.signingKey("k")?.x)
        assertNull(keys.factor("k", ByteArray(1)))
        keys.createFactor("k")
        assertNull(keys.signingKey("k"))
        assertNotNull(keys.factor("k", ByteArray(1)))
        assertEquals(setOf("k"), keys.names())
    }

    @Test
    fun aFactorIsStableAndDependsOnEverything() {
        val keys = keys()
        keys.createFactor("a/pin")
        keys.createFactor("b/pin")
        val secret = "secret".toByteArray()
        val value = checkNotNull(keys.factor("a/pin", secret))
        assertEquals(32, value.size)
        assertArrayEquals(value, keys().factor("a/pin", secret))
        assertFalse(value.contentEquals(keys.factor("b/pin", secret)))
        assertFalse(value.contentEquals(keys.factor("a/pin", secret + 0)))
        assertNull(keys.factor("c/pin", secret))
        keys.createFactor("a/pin")
        assertFalse(value.contentEquals(keys.factor("a/pin", secret)))
    }

    @Test
    fun onlyOurOwnKeysAreSeenAndDeleted() {
        val theirs = keys(THEIRS)
        theirs.createFactor("x")
        val keys = keys()
        val key = keys.createSigningKey("a")
        keys.createFactor("b")
        assertEquals(setOf("a", "b"), keys.names())
        keys.delete("a")
        keys.delete("x")
        assertEquals(setOf("b"), keys.names())
        assertNull(keys.signingKey("a"))
        assertThrows(PhoneFault::class.java) { key.sign(ByteArray(1)) }
        assertEquals(setOf("x"), theirs.names())
    }

    @Test
    fun aWrappedKeyOpensOnlyUnderItsName() {
        val key = ByteArray(32) { it.toByte() }
        val wrapped = wrap().wrap("a", key)
        val other = wrap().wrap("b", key)
        assertFalse(wrapped.toList().windowed(8).any { it == key.toList().subList(0, 8) })
        assertArrayEquals(key, wrap().unwrap("a", wrapped))
        assertNull(wrap().unwrap("b", wrapped))
        assertNull(wrap().unwrap("a", other))
        assertNull(wrap().unwrap("c", wrapped))
        for (i in wrapped.indices) {
            val bent = wrapped.clone().also { it[i] = (it[i] + 1).toByte() }
            assertNull(wrap().unwrap("a", bent))
        }
        assertNull(wrap().unwrap("a", wrapped.copyOf(wrapped.size - 1)))
        assertNull(wrap().unwrap("a", ByteArray(0)))
        wrap().delete("a")
        assertNull(wrap().unwrap("a", wrapped))
        assertArrayEquals(key, wrap().unwrap("b", other))
    }

    /** With the platform's own check, not with ours. */
    private fun verifies(key: SigningKey, message: ByteArray, signature: ByteArray): Boolean {
        val curve = AlgorithmParameters.getInstance("EC").run {
            init(ECGenParameterSpec("secp256r1"))
            getParameterSpec(ECParameterSpec::class.java)
        }
        val point = ECPoint(BigInteger(1, key.x), BigInteger(1, key.y))
        val public = KeyFactory.getInstance("EC").generatePublic(ECPublicKeySpec(point, curve))
        assertEquals(64, signature.size)
        val numbers = listOf(signature.copyOfRange(0, 32), signature.copyOfRange(32, 64))
            .map { BigInteger(1, it).toByteArray() }
        val content = numbers.fold(ByteArray(0)) { der, n -> der + byteArrayOf(2, n.size.toByte()) + n }
        return Signature.getInstance("SHA256withECDSA").run {
            initVerify(public)
            update(message)
            verify(byteArrayOf(0x30, content.size.toByte()) + content)
        }
    }

    protected companion object {
        const val OURS = "test.ours."
        const val THEIRS = "test.theirs."
        const val WRAPS = "test.wraps."
    }
}
