// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import kotlinx.coroutines.runBlocking
import org.junit.Assert.fail
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/**
 * Runs the form tests that this app shares with the browser app, whose engine is another one. They are how we know that
 * a person gets the same questions, and an office the same records, from both.
 */
@RunWith(Parameterized::class)
internal class ConformanceTest(private val title: String, private val case: ConformanceSuite.Case?) {
    @Test
    fun holds() {
        if (case == null) {
            // Missing cases must never pass as tests that were run.
            if (ConformanceSuite.fromVariable != null) fail("$title: ${ConformanceSuite.fromVariable}")
            assumeTrue(title, false)
            return
        }
        runBlocking { suite.check(case) }
    }

    companion object {
        private val suite = ConformanceSuite.find()

        @JvmStatic
        @Parameterized.Parameters(name = "{0}")
        fun cases(): List<Array<Any?>> {
            val cases = if (suite.hasCases) suite.cases() else emptyList()
            if (cases.isEmpty()) return listOf(arrayOf("there are no conformance cases in the folder", null))
            return cases.map { arrayOf(it.title, it) }
        }
    }
}
