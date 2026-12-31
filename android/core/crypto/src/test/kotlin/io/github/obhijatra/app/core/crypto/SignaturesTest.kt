// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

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

/** P-256: its points, and signatures in both forms. */
class SignaturesTest {
    private val message = "a message".utf8()
    private val key = TestKey.make()

    /** The number of points of the curve. */
    private val n = BigInteger("ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551", 16)
    private val p = BigInteger("ffffffff00000001000000000000000000000000ffffffffffffffffffffffff", 16)

    private fun raw(r: BigInteger, s: BigInteger) = listOf(r, s).fold(ByteArray(0)) { all, number ->
        val bytes = number.toByteArray().takeLast(32).toByteArray()
        all + ByteArray(32 - bytes.size) + bytes
    }

    private fun verifies(signature: ByteArray) = P256.verify(key.x, key.y, signature, message)

    @Test
    fun aGoodSignatureVerifiesAndNoChangedOneDoes() {
        val good = key.sign(message)
        assertTrue(verifies(good))
        assertFalse(P256.verify(key.x, key.y, good, "another message".utf8()))
        for (bit in 0 until 512) {
            val changed = good.copyOf().also { it[bit / 8] = (it[bit / 8].toInt() xor (1 shl bit % 8)).toByte() }
            assertFalse("bit $bit", verifies(changed))
        }
        for (size in listOf(0, 1, 63)) assertFalse(verifies(good.copyOf(size)))
        assertFalse(verifies(good + 0))
    }

    @Test
    fun numbersOutOfRangeAreRefused() {
        val good = key.sign(message)
        val (r, s) = BigInteger(1, good.copyOf(32)) to BigInteger(1, good.copyOfRange(32, 64))
        val zero = BigInteger.ZERO
        val wrong = listOf(zero to zero, zero to s, r to zero, n to s, r to n, n to n)
        for ((a, b) in wrong) assertFalse(verifies(raw(a, b)))
        assertFalse(verifies(ByteArray(64) { -1 }))
        // The second signature that is valid too.
        assertTrue(verifies(raw(r, n - s)))
    }

    @Test
    fun signaturesInBothFormsSurviveTheWayThereAndBack() {
        val one = BigInteger.ONE
        val top = one.shiftLeft(255)
        val numbers = listOf(one, 127.toBigInteger(), 128.toBigInteger(), 255.toBigInteger(), 256.toBigInteger()) +
            listOf(top, top - one, n - one, top.shiftRight(8), one.shiftLeft(247))
        for (r in numbers) {
            for (s in numbers) {
                val der = rawToDer(raw(r, s))
                assertArrayEquals("$r $s", raw(r, s), derToRaw(der))
                assertEquals(der.size - 2, der[1].toInt())
            }
        }
        assertEquals("3006020101020101", hex(rawToDer(raw(one, one))))
        assertEquals("30080202008002020080", hex(rawToDer(raw(128.toBigInteger(), 128.toBigInteger()))))
        assertEquals(72, rawToDer(raw(top, top)).size)
        assertEquals("3006020100020101", hex(rawToDer(raw(BigInteger.ZERO, one))))
    }

    @Test
    fun manyRealSignaturesAreReadAsJavaWritesAndChecksThem() {
        // One number in 256 begins with a zero byte, so there are some among these.
        val curve = AlgorithmParameters.getInstance("EC").run {
            init(ECGenParameterSpec("secp256r1"))
            getParameterSpec(ECParameterSpec::class.java)
        }
        val point = ECPoint(BigInteger(1, key.x), BigInteger(1, key.y))
        val public = KeyFactory.getInstance("EC").generatePublic(ECPublicKeySpec(point, curve))
        repeat(300) { i ->
            val signed = "message $i".utf8()
            val check = Signature.getInstance("SHA256withECDSAinP1363Format")
            check.initVerify(public)
            check.update(signed)
            assertTrue(check.verify(key.sign(signed)))
        }
    }

    @Test
    fun signaturesWithNeedlessZerosAreReadAllTheSame() {
        assertArrayEquals(raw(BigInteger.ONE, BigInteger.TWO), derToRaw(unhex("30080202000102020002")))
    }

    @Test
    fun brokenSignaturesAreRefused() {
        val zeros = "00".repeat(32)
        val wrong = listOf(
            "", "30", "3000", "300602010102", "30060201010201", "300602010102010100",
            "3106020101020101",
            "3006030101020101", "3006020101030101", "3007020101020101", "3005020101020101", "3006020001020101",
            "3006020301020101", "3006020401020101", "3006027f01020101", "300602ff01020101", "3006020101020201",
            "3006020101020001", "3080020101020101", "308106020101020101",
            // A number that needs 33 bytes.
            "3026" + "022101" + zeros + "020101",
            "3026" + "020101" + "022101" + zeros
        )
        for (der in wrong) assertThrows(der, IllegalArgumentException::class.java) { derToRaw(unhex(der)) }
        for (size in listOf(0, 63, 65)) {
            assertThrows(IllegalArgumentException::class.java) { rawToDer(ByteArray(size)) }
        }
    }

    @Test
    fun onlyPointsOfTheCurveAreKeys() {
        assertNotNull(Jwk.of(key.x, key.y))
        assertNull(Jwk.of(key.x, ByteArray(32) { 1 }))
        assertNull(Jwk.of(ByteArray(32), ByteArray(32)))
        assertNull(Jwk.of(key.y, key.x))
        assertNull(Jwk.of(key.x.copyOf(31), key.y))
        assertNull(Jwk.of(key.x + 0, key.y))
        // The other point with the same x is a key too, but not this one.
        val mirrored = raw(BigInteger.ONE, p - BigInteger(1, key.y)).copyOfRange(32, 64)
        assertNotNull(Jwk.of(key.x, mirrored))
        assertFalse(P256.verify(key.x, mirrored, key.sign(message), message))
        // x = 5 is a point; x = p + 5 fits in 32 bytes and stands for the same point.
        val five = BigInteger.valueOf(5)
        val y = squareRoot(five.pow(3) - five * BigInteger.valueOf(3) + curveB)
        assertNotNull(Jwk.of(raw(five, y).copyOf(32), raw(five, y).copyOfRange(32, 64)))
        assertNull(Jwk.of(raw(five + p, y).copyOf(32), raw(five, y).copyOfRange(32, 64)))
    }

    private val curveB = BigInteger("5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604b", 16)

    /** p leaves 3 when divided by 4, so this is a root wherever there is one. */
    private fun squareRoot(square: BigInteger) = square.modPow((p + BigInteger.ONE).shiftRight(2), p)
}
