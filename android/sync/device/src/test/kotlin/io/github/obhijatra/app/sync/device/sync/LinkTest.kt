// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

/** Codes as people type them, and the links of QR codes. */
class LinkTest {
    private val fingerprint = "A".repeat(43)

    private fun assertRefuses(code: Code, read: () -> Unit) =
        assertEquals(code, assertThrows(DeviceError::class.java) { read() }.code)

    @Test
    fun `reads codes however they are typed`() {
        val codes = mapOf(
            "7KQ2MX4T9B" to "7KQ2MX4T9B",
            "7kq2m-x4t9b" to "7KQ2MX4T9B",
            " 7KQ2M X4T9B " to "7KQ2MX4T9B",
            "7KQ2M\u2013X4T9B" to "7KQ2MX4T9B",
            "oil00-11111" to "0110011111",
            "7KQ2MX4T9" to null,
            "7KQ2MX4T9BB" to null,
            "7KQ2MX4T9U" to null,
            "7KQ2MX4T9!" to null
        )
        assertEquals(codes, codes.mapValues { (typed, _) -> readCode(typed) })
    }

    @Test
    fun `shows a code in two halves`() = assertEquals("7KQ2M-X4T9B", showCode("7KQ2MX4T9B"))

    @Test
    fun `reads the link of a QR code`() {
        val link = "https://survey.example.org/collect/#e=7KQ2MX4T9B.$fingerprint\n"
        assertEquals(EnrolmentLink("https://survey.example.org", "7KQ2MX4T9B", fingerprint), readLink(link))
        val here = "http://localhost:8080/collect/#e=7KQ2MX4T9B.$fingerprint"
        assertEquals("http://localhost:8080", readLink(here).url)
    }

    @Test
    fun `refuses links that are not from a server`() {
        val links = listOf(
            "nonsense",
            "https://survey.example.org/collect/",
            "https://survey.example.org/collect/#e=7KQ2MX4T9B",
            "https://survey.example.org/collect/#e=7KQ2MX4T9.$fingerprint",
            "https://survey.example.org/collect/#e=7KQ2MX4T9B.${fingerprint}A",
            "http://survey.example.org/collect/#e=7KQ2MX4T9B.$fingerprint",
            "https://name:word@survey.example.org/collect/#e=7KQ2MX4T9B.$fingerprint",
            "javascript:alert(1)#e=7KQ2MX4T9B.$fingerprint"
        )
        for (link in links) assertRefuses(Code.BAD_LINK) { readLink(link) }
    }

    @Test
    fun `reads an address and a code typed by hand`() {
        val wanted = EnrolmentLink("https://survey.example.org", "7KQ2MX4T9B", fingerprint = "")
        assertEquals(wanted, readTyped("survey.example.org", "7kq2m-x4t9b"))
        assertEquals(wanted, readTyped(" https://survey.example.org/collect/ ", "7kq2m-x4t9b"))
        assertEquals("https://localhost:8080", readTyped("localhost:8080", "7kq2m-x4t9b").url)
        assertRefuses(Code.BAD_LINK) { readTyped("http://survey.example.org", "7kq2m-x4t9b") }
        assertRefuses(Code.BAD_LINK) { readTyped("not an address", "7kq2m-x4t9b") }
        assertRefuses(Code.BAD_CODE) { readTyped("survey.example.org", "123") }
    }
}
