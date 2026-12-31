// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import org.junit.Assert.assertEquals
import org.junit.Test

class HashesTest {
    @Test
    fun givesTheResultsOfTheStandard() {
        assertEquals("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", sha256("abc"))
        assertEquals("47DEQpj8HBSa-_TImW-5JCeuQeRkm5NMpJWZG3hSuFU", sha256Base64url(""))
        // printf %s অভিযাত্রা | sha256sum
        assertEquals("282aae3e3f43f20043e089667def8e534117e75c3973181e24db17b846d5177b", sha256("অভিযাত্রা"))
    }

    @Test
    fun hashesAStreamPieceByPiece() {
        val bytes = randomBytes(200_001)
        assertEquals(Digest(sha256(bytes), 200_001), digestOf(bytes.inputStream()))
        assertEquals(Digest(sha256(""), 0), digestOf(ByteArray(0).inputStream()))
    }

    @Test
    fun aHasherBeginsAgainAfterItsResult() {
        val hasher = Hasher()
        repeat(2) {
            hasher.add("xabcx".utf8(), 1, 2)
            hasher.add("c".utf8())
            assertEquals(Digest(sha256("abc"), 3), hasher.digest())
        }
    }

    @Test
    fun aFormKeyHasTheFingerprintThatItsHoldersPageShows() {
        // The first 20 letters of the base32 form of its SHA-256, checked with Python's base64 module.
        assertEquals("rqmh rwxf 4msl pdvj bbn5", fingerprintOf("age1pq1example"))
        assertEquals("grYVjA6GS1B_", shortFingerprint("grYVjA6GS1B_xfMj4beocsknyFvvL6dSSAU8-VAh0VI"))
    }
}
