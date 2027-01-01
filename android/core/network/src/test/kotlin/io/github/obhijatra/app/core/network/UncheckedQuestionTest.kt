// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import java.io.IOException
import kotlinx.coroutines.runBlocking
import okhttp3.Dns
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class UncheckedQuestionTest : UncheckedQuestionCases() {
    /** Every single byte comes in time, and there is always one more. */
    @Test
    fun givesUpAnAnswerThatDripsForEver() {
        val dripping = OfficeServer(MadeUpOffice().chain) {
            write("HTTP/1.1 200 OK\r\n\r\n".encodeToByteArray())
            while (true) {
                write(' '.code)
                flush()
                Thread.sleep(50)
            }
        }
        dripping.use {
            val start = System.nanoTime()
            assertThrows(IOException::class.java) {
                runBlocking { UncheckedSite(Dns.SYSTEM, mostMs = 1000).ask(it.url) }
            }
            val ms = (System.nanoTime() - start) / 1_000_000
            assertTrue("$ms ms", ms in 900..5000)
            assertEquals(1, it.heard.size)
        }
    }
}
