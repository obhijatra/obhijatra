// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import javax.crypto.spec.SecretKeySpec
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class StretchingTest {
    private val least = StretchCost(memory = 19_456, passes = 2, lanes = 1)

    @Test
    fun argon2idGivesTheResultOfTheReferenceImplementation() {
        // echo -n password | argon2 somesaltsomesalt -id -t 2 -k 19456 -p 1, checked with Go's argon2 package
        val out = stretch("password", "somesaltsomesalt".utf8(), least)
        assertEquals("2b5dc4054886ec957ef59c73b661c54dd6fb274590b278f657c6d96aac8fa6d1", hex(out))
    }

    @Test
    fun argon2idDependsOnEveryPartOfItsInput() {
        val salt = ByteArray(16)
        val small = StretchCost(memory = 64, passes = 2, lanes = 1)
        val all = listOf(
            stretch("482915", salt, small),
            stretch("482916", salt, small),
            stretch("482915", ByteArray(16) { 1 }, small),
            stretch("482915", salt, small.copy(memory = 72)),
            stretch("482915", salt, small.copy(passes = 3)),
            stretch("482915", salt, small.copy(lanes = 2))
        )
        assertEquals(all.size, all.map(::hex).toSet().size)
        assertEquals(hex(all[0]), hex(stretch("482915", salt, small)))
        assertNotEquals(hex(all[0]), hex(stretch("৪৮২৯১৫", salt, small)))
    }

    @Test
    fun hmacGivesTheResultsOfTheStandard() {
        // RFC 4231, test cases 1 and 2
        fun mac(key: ByteArray, message: String) = hex(hmacSha256(SecretKeySpec(key, "HmacSHA256"), message.utf8()))
        assertEquals(
            "b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7",
            mac(ByteArray(20) { 11 }, "Hi There")
        )
        assertEquals(
            "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843",
            mac("Jefe".utf8(), "what do ya want for nothing?")
        )
    }

    @Test
    fun hkdfGivesTheResultsOfTheStandard() {
        // RFC 5869, test cases 1 to 3
        val secret = ByteArray(22) { 11 }

        fun range(from: Int, to: Int) = ByteArray(to - from + 1) { (from + it).toByte() }
        assertEquals(
            "3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865",
            hex(hkdfSha256(secret, range(0, 12), range(0xf0, 0xf9), 42))
        )
        assertEquals(
            "b11e398dc80327a1c8e7f78c596a49344f012eda2d4efad8a050cc4c19afa97c59045a99cac7827271cb41c65e590e09" +
                "da3275600c2f09b8367793a9aca3db71cc30c58179ec3e87c14c01d5c1f3434f1d87",
            hex(hkdfSha256(range(0, 0x4f), range(0x60, 0xaf), range(0xb0, 0xff), 82))
        )
        assertEquals(
            "8da4e775a563c18f715f802a063c5a31b8a11f5c5ee1879ec3454e5f3c738d2d9d201395faa4b61a96c8",
            hex(hkdfSha256(secret, ByteArray(0), ByteArray(0), 42))
        )
    }
}
