// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.FormSource
import java.util.concurrent.CyclicBarrier
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** ADR-18 D4: JavaRosa work runs one task at a time, whichever thread asks. */
class ConfinementTest {
    @Test
    fun engineTasksNeverOverlap() = runBlocking<Unit> {
        // All sessions share one form, so what they do must not get mixed up either.
        val form = JavaRosaFormEngine().load(FormSource(TestForms.consent.toByteArray()))
        coroutineScope {
            repeat(CALLERS) { caller -> launch(Dispatchers.IO) { form.open().use { fillIn(it, caller) } } }
        }
        assertEquals(1, EngineDispatcher.probe.peak)
        val threads = coroutineScope {
            List(200) { async(Dispatchers.IO) { EngineDispatcher.run { Thread.currentThread().name } } }.awaitAll()
        }.toSet()
        Evidence.write(
            "confinement",
            listOf(
                "#### One engine task at a time, JavaRosa ${Evidence.javaRosaVersion}",
                "- $CALLERS callers on different threads, $ROUNDS rounds each: at most " +
                    "${EngineDispatcher.probe.peak} engine task ran at any moment.",
                "- 200 engine tasks ran on ${threads.size} different pool thread(s), one at a time: the dispatcher " +
                    "limits JavaRosa to one task at a time; it does not tie JavaRosa to one thread."
            )
        )
    }

    private suspend fun fillIn(session: FormSession, caller: Int) {
        val consent = checkNotNull(session.find("/data/consent")).id
        val name = checkNotNull(session.find("/data/name")).id
        session.setAnswer(consent, Answer.One("yes"))
        repeat(ROUNDS) { round ->
            session.next()
            session.setAnswer(name, Answer.Text("caller $caller, round $round"))
            session.previous()
        }
        val record = (session.finalise() as FinaliseResult.Ready).record.xml
        assertTrue(record, "<name>caller $caller, round ${ROUNDS - 1}</name>" in record)
    }

    @Test
    fun controlTheProbeSeesOverlapWhenWorkIsNotConfined() = runBlocking<Unit> {
        val probe = ConcurrencyProbe()
        val barrier = CyclicBarrier(2)
        coroutineScope {
            repeat(2) { launch(Dispatchers.IO) { probe.measure { barrier.await(10, TimeUnit.SECONDS) } } }
        }
        assertEquals(2, probe.peak)
    }

    private companion object {
        const val CALLERS = 8
        const val ROUNDS = 100
    }
}
