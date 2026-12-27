// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** A form whose records are not to stay on the phone: each goes when its receipt arrives, and not at some later time. */
class KeepNoneTest {
    private fun keepsNone(test: suspend Field.() -> Unit) = atWork({
        addForm("form-1", """{"settings":{"auto_send":true,"keep_sent_days":0,"allow_edit_sent":true}}""")
    }, test = test)

    private suspend fun Field.ids() = records().map { it.id }

    /** Makes records while there is no connection. */
    private suspend fun Field.offline(make: suspend () -> List<Made>): List<Made> {
        line = noNetwork
        return make().also { direct() }
    }

    @Test
    fun `it goes also if the connection breaks on the next record`() = keepsNone {
        val (first, second) = offline { listOf(record(), record(files = mapOf("photo.jpg" to noise(300_000)))) }
        between(at("PATCH", "/packages/") { noNetwork })
        sync()
        assertTrue(first.instance in server.packages.records)
        assertEquals(listOf(second.id), ids())
    }

    @Test
    fun `it goes also while the person fills in the next one`() = keepsNone {
        val next = checkNotNull(checkNotNull(vault.library.begin("form-1")).open)
        record()
        sync()
        assertEquals(emptyList<String>(), ids())
        next.close()
    }

    @Test
    fun `it goes also when the receipt could be stored only later`() = keepsNone {
        val (made) = offline { listOf(record()) }
        // The answer comes, and then there is no room for anything any more.
        between { next -> { r -> next(r).also { isDiskFull = { made.instance in server.packages.records } } } }
        sync()
        assertEquals(listOf(made.id), ids())
        isDiskFull = { false }
        pass(5 * MINUTES)
        assertEquals(emptyList<String>(), ids())
        assertEquals(1, server.packages.stored.size)
    }

    @Test
    fun `it goes also when an earlier store of the person has handed it in`() = keepsNone {
        offline { listOf(record()) }
        val old = person
        server.packages.fail = { "busy" }
        join(account)
        bringOver(old)
        assertEquals(1, ids().size)
        server.packages.fail = { null }
        pass(10 * MINUTES)
        assertEquals(devices.first(), server.packages.records.values.single().device)
        assertEquals(emptyList<String>(), ids())
    }

    @Test
    fun `it goes also when its package was here before it`() = keepsNone {
        val who = account
        offline { listOf(record()) }
        server.restore(forms = true)
        sync()
        val old = person
        join(who)
        pass(5 * MINUTES)
        assertEquals(1, server.packages.stored.size)
        bringOver(old)
        assertEquals(emptyList<String>(), ids())
    }
}
