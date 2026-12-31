// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.Tables
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The sealed bytes of one record cannot be read any more. The others go, and the person can have it made again. */
class UnreadableTest {
    /** The part of the disk under a piece of a package has gone bad. 0 is the content. */
    private suspend fun Field.damage(made: Made, part: Int) = vault.db.write { tx ->
        val p = Tables.outbox.by(tx, "record", made.id).single()
        val bytes = checkNotNull(Tables.sealed.get(tx, p.bytes, part, 0))
        Tables.sealed.put(tx, p.bytes, part, 0, box = bytes.copyOf(bytes.size - 1))
    }

    /** The disk gives this error, and not the bytes, as often as [isBroken] says. */
    private fun Field.breakReading(isBroken: () -> Boolean) {
        val before = phone.databases.fault
        phone.databases.fault = { sql ->
            before(sql)
            if (sql.startsWith("SELECT") && "FROM sealed" in sql && isBroken()) {
                throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE)
            }
        }
    }

    private fun othersGo(part: Int) = atWork {
        line = noNetwork
        val broken = record(files = mapOf("a.jpg" to "photo".utf8()))
        val others = listOf(record(), record(files = mapOf("b.jpg" to noise(300_000))))
        damage(broken, part)
        direct()
        sync()
        assertEquals(others.map { it.instance }.toSet(), server.packages.records.keys)
        assertEquals(listOf(1, 1, Code.DAMAGED), listOf(state.unsent, state.attention, state.error))
        assertEquals(State.ATTENTION to "damaged", summary(broken.id).run { state to reason })
        // Nobody has to wait for it, and it does not go again and again.
        val before = server.log.size
        pass(4 * MINUTES)
        assertEquals(before, server.log.size)

        engine.retry(broken.id)
        sync()
        assertEquals(listOf("photo"), received(broken))
        assertEquals(listOf(0, 0, null), listOf(state.unsent, state.attention, state.error))
    }

    @Test
    fun `a record whose answers cannot be read needs a person, and the others go`() = othersGo(part = 0)

    @Test
    fun `a record with a photo that cannot be read needs a person, and the others go`() = othersGo(part = 1)

    @Test
    fun `it is kept where nobody can make it again, and the office hears that it is unsent`() = atWork {
        line = noNetwork
        val broken = record()
        val other = record(files = mapOf("a.jpg" to "photo".utf8()))
        damage(broken, 0)
        direct()
        server.packages.fail = { "busy" }
        server.order("c-1", """{"type":"wipe","records":"send"}""")
        sync()
        server.packages.fail = { null }
        repeat(2) { sync() }
        assertEquals(setOf(other.instance), server.packages.records.keys)
        assertEquals(listOf(true, 1, 1), listOf(state.locked, state.unsent, state.attention))
        assertEquals(1L, server.devices.values.single().checkIns.last()["unsent"].asWhole())
    }

    @Test
    fun `it is tried again by itself while the disk may only be out of reach`() = atWork {
        line = noNetwork
        val made = record()
        pass(MINUTES)
        direct()
        var faults = Int.MAX_VALUE
        breakReading { faults-- > 0 }
        sync()
        assertEquals(listOf(1, 0, Code.STORAGE_UNAVAILABLE), listOf(state.unsent, state.attention, state.error))
        pass(20 * MINUTES)
        assertEquals(1 to 1, state.unsent to state.attention)
        // The person presses "Send now" once more, and this time the first try alone goes wrong.
        faults = 1
        sync()
        pass(20 * MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertEquals(listOf(0, 0, null), listOf(state.unsent, state.attention, state.error))
    }

    @Test
    fun `a bad place on the disk under one record holds up no other`() = atWork {
        line = noNetwork
        record()
        val second = record()
        direct()
        var failedAt = 0L
        // Whatever is read next at the same moment belongs to the second record.
        breakReading { (phone.now() != failedAt).also { failedAt = phone.now() } }
        sync()
        assertTrue(second.instance in server.packages.records)
        assertEquals(PackageState.WAITING to 1, outbox().single().run { state to attempts })
        assertNull(outbox().single().outcome)
    }
}
