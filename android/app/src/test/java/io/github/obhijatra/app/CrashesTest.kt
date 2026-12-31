// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import java.io.PrintWriter
import java.io.StringWriter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class CrashesTest {
    private val before = Thread.getDefaultUncaughtExceptionHandler()

    @After
    fun putBack() = Thread.setDefaultUncaughtExceptionHandler(before)

    private fun textOf(error: Throwable) = StringWriter().also { error.printStackTrace(PrintWriter(it)) }.toString()

    @Test
    fun whereItHappenedStaysAndTheWordsGo() {
        val error = IllegalStateException("cannot show Rahima", NumberFormatException("For input string: \"Rahima\""))
        error.addSuppressed(IllegalArgumentException("Rahima"))
        val text = textOf(withoutWords(error))
        assertFalse(text, "Rahima" in text)
        assertTrue(text, "java.lang.IllegalStateException" in text && "java.lang.NumberFormatException" in text)
        assertArrayEquals(error.stackTrace, withoutWords(error).stackTrace)
    }

    @Test
    fun causesThatGoRoundInACircleEnd() {
        val a = IllegalStateException("a")
        val b = IllegalStateException("b", a)
        a.initCause(b)
        assertFalse(textOf(withoutWords(a)).isEmpty())
    }

    @Test
    fun androidHearsOfAnErrorInACoroutineWithoutItsWords() {
        val heard = mutableListOf<Throwable>()
        Thread.setDefaultUncaughtExceptionHandler { _, error -> heard += error }
        keepWordsOutOfCrashes()
        val ours = Thread.getDefaultUncaughtExceptionHandler()
        keepWordsOutOfCrashes()
        assertSame("once is enough", ours, Thread.getDefaultUncaughtExceptionHandler())
        runBlocking { CoroutineScope(Dispatchers.Default).launch { error("Rahima") }.join() }
        assertEquals(1, heard.size)
        assertFalse(textOf(heard.single()), "Rahima" in textOf(heard.single()))
    }
}
