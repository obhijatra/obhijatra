// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.FormSource
import java.util.TimeZone
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/**
 * Runs the form tests that this app shares with the browser app, whose engine is another one. They are how we know that
 * a person gets the same questions, and an office the same records, from both.
 */
@RunWith(Parameterized::class)
internal class ConformanceTest(private val title: String, private val case: ConformanceSuite.Case?) {
    private val zone = TimeZone.getDefault()

    @Before
    fun setClock() = TimeZone.setDefault(TimeZone.getTimeZone("Asia/Dhaka"))

    @After
    fun resetClock() = TimeZone.setDefault(zone)

    @Test
    fun holds() {
        if (case == null) {
            // Missing cases must never pass as tests that were run.
            if (ConformanceSuite.fromVariable != null) fail("$title: ${ConformanceSuite.fromVariable}")
            assumeTrue(title, false)
            return
        }
        if (case.case == null) mustRefuse(case.file) else run(case.file, case.case)
    }

    private fun run(file: Json, case: Json) = runBlocking {
        val start = case.map("start")
        val source = FormSource(suite.form(file), files(file), start["lastSaved"] as String?)
        @Suppress("UNCHECKED_CAST")
        ConformanceRun(JavaRosaFormEngine().load(source), start).run(case.any("steps") as List<Map<String, Any?>>)
    }

    private fun mustRefuse(file: Json) = runBlocking {
        val expected = file.map("refused")
        try {
            JavaRosaFormEngine().load(FormSource(suite.form(file), files(file)))
        } catch (e: FormException) {
            assertEquals(e.toString(), expected["code"], e.code.key)
            val mentions = expected["mentions"] as String?
            assertTrue(
                "$e does not mention $mentions",
                mentions == null || mentions in e.details.values.joinToString("\n")
            )
            return@runBlocking
        }
        fail("the form was opened")
    }

    private fun files(file: Json): FormFiles {
        val files = suite.files(file)
        return FormFiles { name -> files[name]?.inputStream() }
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
