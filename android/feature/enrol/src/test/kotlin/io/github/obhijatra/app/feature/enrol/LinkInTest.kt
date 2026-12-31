// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Finding the link of a code in what people copy, share and scan. */
class LinkInTest {
    private val fingerprint = "k7Qd2mIl0Oab_-".repeat(4).take(43)
    private val tail = "survey.example.org/collect/#e=7KQ2MX4T9B.$fingerprint"
    private val link = EnrolmentLink("https://survey.example.org", "7KQ2MX4T9B", fingerprint)

    @Test
    fun `a link is found by itself and in a message`() {
        for (text in listOf(
            "https://$tail",
            "  https://$tail\n",
            "Hello! Join here: https://$tail. See you at the well",
            "Link:https://$tail",
            "<https://$tail>",
            "এখানে যোগ দিন https://$tail।",
            "one https://other.example.org/page and\nhttps://$tail",
            // As chat apps show it.
            tail,
            "HTTPS://$tail"
        )) {
            assertEquals(text, link, linkIn(text))
        }
        assertEquals(
            link.copy(url = "http://localhost:8080"),
            linkIn("http://localhost:8080/#e=7KQ2MX4T9B.$fingerprint")
        )
    }

    @Test
    fun `anything else is no link`() {
        for (text in listOf(
            "",
            "4006381333931",
            "https://survey.example.org/collect/",
            "https://survey.example.org/collect/#e=7KQ2MX4T9B",
            "https://survey.example.org/collect/#e=7KQ2MX4T9B.k7Qd2mIl0Oab",
            "https://${tail}x",
            "https://survey.example.org/collect/#e=7KQ2M.$fingerprint",
            // Everybody on the way could read the code.
            "http://$tail"
        )) {
            assertNull(text, linkIn(text))
        }
    }
}
