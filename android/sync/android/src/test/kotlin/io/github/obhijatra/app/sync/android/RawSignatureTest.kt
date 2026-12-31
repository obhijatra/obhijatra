// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import java.security.SignatureException
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class RawSignatureTest {
    private fun der(r: ByteArray, s: ByteArray) =
        byteArrayOf(0x30, (r.size + s.size + 4).toByte(), 2, r.size.toByte()) + r + byteArrayOf(2, s.size.toByte()) + s

    private fun bytes(size: Int, first: Int) = ByteArray(size) { 7 }.also { it[0] = first.toByte() }

    @Test
    fun signBytesGoAndMissingZerosComeBack() {
        // A leading zero because the number would otherwise look negative; one byte short; a single byte.
        assertArrayEquals(
            bytes(32, 0x80) + ByteArray(1) + bytes(31, 0x7f),
            rawSignature(der(ByteArray(1) + bytes(32, 0x80), bytes(31, 0x7f)))
        )
        assertArrayEquals(
            ByteArray(31) + 1 + bytes(32, 0x11),
            rawSignature(der(byteArrayOf(1), bytes(32, 0x11)))
        )
    }

    @Test
    fun whatIsNoSignatureIsRefused() {
        val good = der(bytes(32, 0x11), bytes(32, 0x12))
        val tooLong = der(bytes(34, 0x11), bytes(32, 0x12))
        val notANumber = good.clone().also { it[2] = 3 }
        val empty = der(ByteArray(0), bytes(32, 0x12))
        for (bad in listOf(tooLong, notANumber, empty, ByteArray(0)) + (0 until good.size).map(good::copyOf)) {
            assertThrows(SignatureException::class.java) { rawSignature(bad) }
        }
    }
}
