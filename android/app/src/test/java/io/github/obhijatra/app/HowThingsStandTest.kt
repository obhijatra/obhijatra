// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/** A test that waited in vain says why. */
internal class HowThingsStandTest : WholeApp() {
    @Test
    fun `whoever waited in vain for the forms reads how they stand`() {
        works()
        hand.sees(WaterPoint.title)
        val vain = assertThrows(AssertionError::class.java) { hand.until("the well is dry") { error("never") } }

        val told = vain.suppressed.map { it.message.orEmpty() }
        val lists = told.single { it.startsWith("How the lists stand:") }.lines()
        assertEquals(
            listOf(
                "somebody works: true, the store is open: true",
                "while somebody works: goes on",
                "forms: here Here for 1, reasons",
                "records: here Here for 1, reasons",
                "at Working(at=FORMS): goes on",
                "page: Here for 1",
                "state: FormsState for 1"
            ),
            lists.drop(1).map { it.replace(Regex("(?<=reasons) \\d+, done \\d+"), "") }
        )
        val threads = told.single { it.startsWith("What every thread does:") }
        assertTrue(threads, "HowThingsStandTest" in threads && "DefaultDispatcher-worker-1: " in threads)
    }
}
