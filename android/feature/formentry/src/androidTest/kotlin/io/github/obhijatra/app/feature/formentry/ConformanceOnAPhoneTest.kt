// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.feature.formentry

import android.content.res.AssetManager
import androidx.test.platform.app.InstrumentationRegistry
import io.github.obhijatra.app.engine.javarosa.ConformanceSuite
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/**
 * The form tests that this app shares with the browser app, on Android itself: its patterns, dates, numbers and XML
 * reader are not those of the PC on which the engine's other tests run.
 */
@RunWith(Parameterized::class)
class ConformanceOnAPhoneTest(private val title: String, private val case: ConformanceSuite.Case?) {
    @Test
    fun holds() {
        if (case == null) {
            // Missing cases must never pass as tests that were run.
            val expected = InstrumentationRegistry.getArguments().getString("formTests")
            assertEquals(title, "false", expected)
            assumeTrue(title, false)
        }
        runBlocking { suite.check(checkNotNull(case)) }
    }

    companion object {
        private val PARTS = setOf("cases", "forms", "lists")
        private val suite: ConformanceSuite by lazy {
            val instrumentation = InstrumentationRegistry.getInstrumentation()
            val folder = File(instrumentation.targetContext.cacheDir, "conformance")
            val assets = instrumentation.context.assets
            for (part in assets.list("").orEmpty().filter { it in PARTS }) assets.copy(part, folder)
            ConformanceSuite(folder)
        }

        private fun AssetManager.copy(path: String, to: File) {
            val inside = list(path).orEmpty()
            if (inside.isNotEmpty()) return inside.forEach { copy("$path/$it", to) }
            val file = File(to, path)
            file.parentFile?.mkdirs()
            open(path).use { from -> file.outputStream().use(from::copyTo) }
        }

        @JvmStatic
        @Parameterized.Parameters(name = "{0}")
        fun cases(): List<Array<Any?>> {
            val cases = if (suite.hasCases) suite.cases() else emptyList()
            if (cases.isEmpty()) return listOf(arrayOf("there are no form tests in this build", null))
            return cases.map { arrayOf(it.title, it) }
        }
    }
}
