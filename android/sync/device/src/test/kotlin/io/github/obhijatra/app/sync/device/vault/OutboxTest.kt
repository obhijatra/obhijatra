// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.Hasher
import io.github.obhijatra.app.core.crypto.digestOf
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.seal
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_UNAVAILABLE
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_A_DRAFT
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.TestKey
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.yield
import kotlinx.serialization.builtins.serializer
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** What the sync does with the store, and what the phone keeps for everyone. */
class OutboxTest {
    private suspend fun Place.waiting(name: String, parts: List<ByteArray>): PackageRow {
        parts.forEachIndexed { n, bytes -> vault.outbox.sealedTo(name, n).use { it.write(bytes) } }
        return PackageRow(
            id = "id-of-$name",
            device = "device-1",
            seq = 1,
            record = "record-1",
            instance = "uuid:1",
            form = "form-1",
            version = "v1",
            mode = "sealed",
            manifest = "",
            hash = "",
            bytes = name,
            parts = parts.map { Part(digestOf(it.inputStream())) },
            createdAt = 0
        )
    }

    @Test
    fun `sealed bytes are read from any place, without the PIN`() = onPhone {
        vault.lock()
        val parts = listOf(madeUp(10), madeUp(2 * PIECE + 7), madeUp(PIECE))
        val p = waiting("a", parts)
        for (n in parts.indices) assertArrayEquals(parts[n], vault.outbox.read(p, n, 0, parts[n].size))
        for ((from, length) in listOf(0 to 1, PIECE - 5 to 10, PIECE to PIECE + 7, 2 * PIECE + 6 to 1, 5 to 0)) {
            val read = vault.outbox.read(p, 1, from.toLong(), length)
            assertArrayEquals(parts[1].copyOfRange(from, from + length), read)
        }
        assertFails(DAMAGED) { vault.outbox.read(p, 1, 2L * PIECE, 8) }
        assertFails(DAMAGED) { vault.outbox.read(p, 2, PIECE.toLong(), 1) }
        assertFails(DAMAGED) { vault.outbox.read(p, 3, 0, 1) }
    }

    @Test
    fun `sealed bytes that no package names are swept up, and those of a package never`() = onPhone {
        vault.addForm()
        val p = vault.finish(vault.newDraft())
        waiting("orphan", listOf(madeUp(PIECE + 1)))
        // Not while somebody is still writing.
        vault.writing.write { vault.sweep() }
        assertEquals(setOf(p.bytes, "orphan"), vault.db.read { Tables.sealed.files(it) }.toSet())
        vault.outbox.discard(p.id)
        reopen()
        assertEquals(listOf(p.bytes), vault.db.read { Tables.sealed.files(it) })
        vault.outbox.discard("orphan")
    }

    @Test
    fun `sweeping takes what an app that died left half done, and nothing else`() = onPhone {
        vault.addForm()
        val record = vault.newDraft()
        vault.addFile(record, "kept.jpg", "kept".toByteArray())
        vault.files.begin("library-file", LIBRARY, Label("l", ""), 10)
        vault.files.append("library-file", "123".toByteArray())
        vault.files.begin("half", record, Label("h", ""), 10)
        vault.files.append("half", "12345".toByteArray())
        vault.files.begin("orphan", "no-such-record", Label("o", ""), 1)
        vault.files.append("orphan", "1".toByteArray())
        reopen()
        val left = vault.db.read { tx -> Tables.files.all(tx).map { it.owner to it.have } }.toSet()
        assertEquals(setOf(record to 4L, LIBRARY to 3L), left)
        assertEquals(2, vault.db.read { Tables.chunks.files(it).size })
        // A download goes on where it stopped.
        assertEquals(5, vault.files.append("library-file", "45".toByteArray()))
    }

    @Test
    fun `sealing ends when nobody waits for it any more`() = onPhone(work = Dispatchers.IO) {
        var ended: Throwable? = null
        val sealing = test.launch(Dispatchers.IO) {
            try {
                val keys = listOf(siteIdentity.recipient)
                vault.outbox.sealedTo("long", 0).use { seal(keys, madeUpStream(1L shl 40), it) }
            } catch (e: CancellationException) {
                ended = e
                throw e
            }
        }
        while (vault.db.read { Tables.sealed.files(it) }.isEmpty()) yield()
        sealing.cancelAndJoin()
        assertTrue("$ended", ended is CancellationException)
    }

    @Test
    fun `a video that is larger than the app's memory is stored, sealed and opened piece by piece`() =
        onPhone(5.minutes) {
            // The test itself has 192 MB; see build.gradle.kts.
            val size = 300L shl 20
            assertTrue(Runtime.getRuntime().maxMemory() < size)
            vault.addForm()
            val record = vault.newDraft()
            val file = vault.files.add(record, "a.mp4", "video/mp4", madeUpStream(size), size)
            val hash = digestOf(madeUpStream(size))
            assertEquals(hash, vault.files.content(file.id).stream().use(::digestOf))
            val p = vault.finish(record)
            assertTrue(p.parts[1].size > size)
            var at = 0L
            val sent = Hasher()
            while (at < p.parts[1].size) {
                val n = minOf(PIECE.toLong(), p.parts[1].size - at).toInt()
                sent.add(vault.outbox.read(p, 1, at, n), 0, n)
                at += n
            }
            assertEquals(p.parts[1].digest, sent.digest())
        }

    @Test
    fun `a record becomes a package only from the state it is in, and only at the end of the chain`() = onPhone {
        vault.addForm()
        val id = vault.newDraft()
        val row = checkNotNull(vault.records.row(id))
        val p = waiting("a", listOf(madeUp(1))).copy(id = "a", record = id)

        fun packed(before: ChainState, from: RecordState) =
            Packed(p.copy(seq = before.seq + 1), before, setOf(from), row.box, null, emptyList(), emptySet(), 1)
        assertFails(NOT_A_DRAFT) { vault.outbox.commit(packed(ChainState(), RecordState.FINAL)) }
        val e = runCatching { vault.outbox.commit(packed(ChainState(4, "x"), RecordState.DRAFT)) }.exceptionOrNull()
        assertTrue("$e", e is IllegalStateException)
        assertEquals(RecordState.DRAFT, vault.records.row(id)?.state)
        assertEquals(ChainState(), vault.outbox.chain())
        vault.outbox.commit(packed(ChainState(), RecordState.DRAFT))
        assertEquals(RecordState.FINAL, vault.records.row(id)?.state)
        // Sealed once more, the old package goes.
        waiting("b", listOf(madeUp(1)))
        val again = Packed(
            p.copy(id = "b", bytes = "b", seq = 2),
            vault.outbox.chain(),
            setOf(RecordState.FINAL, RecordState.SENT),
            row.box,
            null,
            emptyList(),
            emptySet(),
            1
        )
        vault.outbox.commit(again)
        assertEquals(listOf("b"), vault.db.read { tx -> Tables.outbox.all(tx).map { it.id } })
        assertEquals(listOf("b"), vault.db.read { Tables.sealed.files(it) })
    }

    // ---- What the phone keeps for everyone ----

    @Test
    fun `keys that belong to nobody are deleted, and no others`() = onPhone {
        store.registry.lock("x", String.serializer(), "y")
        val mine = phone.keys.names()
        phone.keys.createSigningKey("gone/request")
        phone.keys.createFactor("gone/pin")
        phone.keys.createSigningKey("joining/request")
        val joining = EnrolmentRow("e", "https://a.example", "code", "f", "joining/request", "joining/record", 0)
        store.registry.db.write { Tables.enrolments.put(it, joining) }
        store.registry.sweepKeys()
        assertEquals(mine + "joining/request", phone.keys.names())
        phone.keys.fault = { throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE) }
        assertFails(KEYS_UNAVAILABLE) { store.registry.sweepKeys() }
        phone.keys.fault = {}
        reopen()
    }

    @Test
    fun `earlier enrolments learn the later keys of their site, once`() = onPhone {
        val next = TestKey.make().jwk
        val newest = store.addPerson("person-2") {
            it.copy(siteKeys = it.siteKeys + next, office = it.office.copy(keys = it.siteKeys + next))
        }
        val later = store.vault(newest)
        val elsewhere = store.addPerson("person-3") { it.copy(site = "site-2") }
        repeat(2) { later.shareSiteKeys() }
        assertEquals(later.personRow().siteKeys, row().laterKeys)
        assertEquals(emptyList<Any>(), later.personRow().laterKeys)
        assertEquals(emptyList<Any>(), store.registry.person(elsewhere).laterKeys)
    }

    @Test
    fun `the newest enrolment of an account is known`() = onPhone {
        val me = row()
        store.addPerson("person-2") { it.copy(account = me.account) }
        val newest = store.addPerson("person-3") { it.copy(account = me.account) }
        store.addPerson("person-4")
        assertEquals(newest, newerOf(me, store.registry.people())?.id)
        assertEquals(null, newerOf(store.registry.person(newest), store.registry.people()))
    }
}
