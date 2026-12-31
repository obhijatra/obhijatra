// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.signedHash
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.phone.JdbcDatabases
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.sync.OAK
import io.github.obhijatra.app.sync.device.sync.ShownRow
import io.github.obhijatra.app.sync.device.sync.newTreeForm
import io.github.obhijatra.app.sync.device.sync.visit
import io.github.obhijatra.app.sync.device.sync.visitForm
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The app has died: whatever it was doing, nothing of it goes on. */
private class Died : Error("the app has died")

/**
 * What becomes of the store when the app dies before any one of its SQL statements, and when the disk is full at
 * any of them. Every test does its work once for each statement that it takes, on a copy of the same files.
 */
class SuddenEndTest {
    private val before = "<data><name>Rahima</name></data>"

    /** One round: the store as it was prepared, with something that goes wrong at a statement. */
    private suspend fun Place.round(n: Int, id: String, work: suspend Place.(String) -> Unit) {
        val folder = phone.folder.resolveSibling("${phone.folder.name}-$n")
        val copy = Place(test, TestStore(phone.copyTo(folder)), person)
        try {
            copy.vault.unlock(GOOD_PIN)
            copy.work(id)
            copy.vault.db.close()
            copy.store.registry.db.close()
        } catch (e: Throwable) {
            throw AssertionError("in round $n: $e", e)
        } finally {
            folder.deleteRecursively()
        }
    }

    private suspend fun Place.closeAll() {
        vault.db.close()
        store.registry.db.close()
    }

    /**
     * Lets the app die before the first, second, … statement of [work], starts it again and looks at the store.
     * [judge] is told whether the work had come to its end. Returns how many statements it takes.
     */
    private suspend fun Place.dieEverywhere(
        id: String,
        work: suspend Vault.(String) -> Unit,
        unlock: Boolean = true,
        judge: suspend Place.(id: String, finished: Boolean) -> Unit
    ): Int {
        closeAll()
        for (n in 1..500) {
            var left = n
            round(n, id) {
                phone.databases.fault = { if (--left <= 0) throw Died() }
                val finished = try {
                    vault.work(it)
                    true
                } catch (_: Died) {
                    false
                }
                reopen(unlock)
                judge(it, finished)
            }
            if (left > 0) return n - 1
        }
        error("it never ends")
    }

    /**
     * Fails the first, second, … change of [work] for want of space, that one alone or with everything after it.
     * The app goes on, and [judge] looks at the store after there is space again.
     */
    private suspend fun Place.fillDiskEverywhere(
        id: String,
        work: suspend Vault.(String) -> Unit,
        judge: suspend Place.(id: String) -> Unit
    ): Int {
        closeAll()
        for (n in 1..500) {
            var failed = false
            for (forLong in listOf(false, true)) {
                round(n, id) {
                    val disk = FullDisk(n, forLong)
                    phone.databases.fault = disk
                    val e = runCatching { vault.work(it) }.exceptionOrNull()
                    phone.databases.fault = {}
                    if (e != null) assertEquals("$e", STORAGE_FULL, (e as? DeviceError)?.code)
                    if (e != null) failed = true
                    if (disk.left <= 0 && forLong) assertNotNull("it must be said", e)
                    // What could not even be cleared away goes with the next unlock.
                    if (forLong) vault.unlock(GOOD_PIN)
                    if (e != null) judge(it)
                    // The same thing works once there is space.
                    if (e != null) vault.work(it)
                }
            }
            if (!failed) return n - 1
        }
        error("it never ends")
    }

    /** Says that there is no space at the change number [left]: a statement that writes, or its commit. */
    private class FullDisk(var left: Int, private val forLong: Boolean) : (String) -> Unit {
        private var changed = false

        override fun invoke(sql: String) {
            val writes = listOf("INSERT", "UPDATE", "DELETE", "CREATE").any(sql::startsWith)
            val counts = writes || (sql == "COMMIT" && changed)
            changed = (changed || writes) && sql != "COMMIT"
            if (!counts) return
            left--
            if (left == 0 || (forLong && left < 0)) {
                changed = false
                throw PhoneFault(PhoneFault.Code.STORAGE_FULL)
            }
        }
    }

    // ---- Drafts and files ----

    private suspend fun Place.draftWithFile(): String {
        vault.addForm()
        return vault.newDraft().also { vault.addFile(it, "old.jpg", "old".toByteArray()) }
    }

    private suspend fun Vault.count(table: String) =
        db.read { tx -> tx.query("SELECT count(*) FROM $table") { it.long(0) }.single() }

    @Test
    fun `saving leaves the old answers or the new ones`() = onPhone(5.minutes) {
        val steps = dieEverywhere(
            draftWithFile(),
            { records.save(it, Answers("<new/>", "new", "page 2")) },
            judge = { id, finished ->
                val (xml, title, place) = vault.records.open(id).answers
                val new = xml == "<new/>"
                assertEquals(if (new) listOf("new", "page 2") else listOf("Rahima", null), listOf(title, place))
                assertTrue(new || (!finished && xml == before))
            }
        )
        assertTrue("$steps", steps >= 5)
    }

    @Test
    fun `replacing a file leaves the old one or the new one, and no litter`() = onPhone(5.minutes) {
        val steps = dieEverywhere(
            draftWithFile(),
            { addFile(it, "OLD.jpg", madeUp(3 * PIECE)) },
            judge = { id, finished ->
                val file = vault.files.list(id).single()
                val new = file.name == "OLD.jpg"
                assertTrue(new || !finished)
                val content = vault.contentOf(file.id)
                assertArrayEquals(if (new) madeUp(3 * PIECE) else "old".toByteArray(), content)
                assertEquals(if (new) 3 else 1, vault.count("chunks"))
            }
        )
        assertTrue("$steps", steps >= 15)
    }

    @Test
    fun `a correction is never seen without some of its files`() = onPhone(5.minutes) {
        vault.addForm(data = formData(MAY_EDIT))
        val old = vault.newDraft()
        for (name in listOf("one.jpg", "two.jpg")) vault.addFile(old, name, madeUp(10))
        val sent = vault.finish(old).also { vault.received(it) }
        val steps = dieEverywhere(
            old,
            { newDraft(corrects = it) },
            judge = { id, finished ->
                val draft = vault.records.list(State.DRAFT).singleOrNull()
                assertTrue(draft != null || !finished)
                val owners = listOfNotNull(id, draft?.id)
                for (owner in owners) assertEquals(2, vault.files.list(owner).size)
                // One more file describes the form.
                assertEquals(2L * owners.size + 1, vault.count("files"))
                assertEquals(2L * owners.size + 1, vault.count("chunks"))
                if (draft != null) assertEquals(sent.instance, draft.replaces)
            }
        )
        assertTrue("$steps", steps >= 20)
    }

    @Test
    fun `a full disk is said, keeps what was there and leaves no litter`() = onPhone(5.minutes) {
        val steps = fillDiskEverywhere(
            draftWithFile(),
            {
                addFile(it, "a.jpg", madeUp(PIECE + 1))
                records.save(it, Answers("<new/>", "new"))
            },
            judge = { id ->
                assertEquals("Rahima" to before, vault.records.open(id).answers.run { title to xml })
                val names = vault.files.list(id).map { it.name }
                assertTrue(names == listOf("old.jpg") || names == listOf("a.jpg", "old.jpg"))
                assertEquals(if (names.size == 1) 1 else 3, vault.count("chunks"))
                assertEquals(names.size.toLong(), vault.count("files"))
            }
        )
        assertTrue("$steps", steps >= 10)
    }

    // ---- Finishing a record ----

    /** With an answer to a question that does not apply any more, and where the person was. */
    private val unfinished = Answers("<data><hidden>12</hidden></data>", "Unfinished", "the end")
    private val finished = Answers(visit(OAK, "13", ShownRow("1", "1", "branch")), "Finished")

    /** A record with files that also changes a list, and another one that waits already. */
    private suspend fun Place.richDraft(): String {
        vault.addForm("new", newTreeForm)
        vault.addForm("visit", visitForm)
        val list = """{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name","height"]}"""
        val oak = PulledRow("id-of-oak", OAK, "Oak", 1, mapOf("tree_name" to "Oak", "height" to "12"))
        vault.pull(Pulled(mapOf("list-1" to listOf(oak)), objects = listOf(Triple("list", "list-1", list))))
        vault.finish(vault.newDraft("visit", "visit-v1", before))
        val id = unfinished.run { vault.newDraft("visit", "visit-v1", xml, title, place) }
        vault.addFile(id, "photo.jpg", madeUp(PIECE + 5))
        vault.addFile(id, "left out.jpg", madeUp(7))
        return id
    }

    private suspend fun Vault.finishIt(id: String) = finish(id, but = setOf("left out.jpg"), finished)

    private suspend fun Vault.height() = rows.row("list-1", OAK)?.data?.get("height")

    /** The record is a draft with everything, or a finished one with everything, and nothing in between. */
    private suspend fun Place.assertWhole(id: String): State {
        val (answers, summary) = vault.records.open(id)
        val packages = vault.db.read { Tables.outbox.all(it) }.sortedBy { it.seq }
        val chain = vault.outbox.chain()
        val names = vault.files.list(id).map { it.name }
        assertEquals(packages.size.toLong(), chain.seq)
        assertEquals(packages.last().hash, chain.last)
        assertEquals(packages.map { it.bytes }.toSet(), vault.db.read { Tables.sealed.files(it) }.toSet())
        if (summary.state == State.DRAFT) {
            assertEquals(unfinished, answers)
            assertEquals(1, packages.size)
            assertEquals(listOf("left out.jpg", "photo.jpg"), names)
            assertEquals(0L to "12", vault.count("changes") to vault.height())
        } else {
            assertEquals(State.WAITING, summary.state)
            assertEquals(finished, answers)
            assertEquals(2, packages.size)
            assertEquals(listOf("photo.jpg"), names)
            assertEquals(1L to "13", vault.count("changes") to vault.height())
            val p = packages.last()
            assertEquals(listOf(id, p.hash), listOf(p.record, signedHash(p.manifest)))
            val opened = p.parts.mapIndexed { n, part ->
                val sealed = vault.outbox.read(p, n, 0, part.size.toInt())
                assertEquals(part.sha256, sha256(sealed))
                siteIdentity.open(sealed)
            }
            val content = parseStrictObject(opened[0])
            assertEquals(finished.xml, content["instance"].asText())
            assertArrayEquals(madeUp(PIECE + 5), opened[1])
        }
        assertEquals(names.size + 2L, vault.count("files"))
        return summary.state
    }

    @Test
    fun `an app that dies while it finishes a record has a draft or a finished one`() = onPhone(5.minutes) {
        val states = mutableListOf<State>()
        val steps = dieEverywhere(
            richDraft(),
            { finishIt(it) },
            judge = { id, finished ->
                val state = assertWhole(id)
                states += state
                assertTrue(state == State.WAITING || !finished)
                // It can be finished now, as if nothing had happened.
                if (state == State.DRAFT) vault.finishIt(id)
                assertEquals(State.WAITING, assertWhole(id))
            }
        )
        assertTrue("$steps", steps >= 40)
        // Once finished, it does not become a draft again however much later the app dies.
        assertEquals(states.sorted(), states)
    }

    @Test
    fun `a disk that is full while a record is finished leaves the draft`() = onPhone(5.minutes) {
        val steps = fillDiskEverywhere(
            richDraft(),
            { finishIt(it) },
            judge = { id -> assertEquals(State.DRAFT, assertWhole(id)) }
        )
        assertTrue("$steps", steps >= 13)
    }

    // ---- The rest of the store ----

    @Test
    fun `an app that dies while the PIN is changed has the old one or the new one`() = onPhone(5.minutes) {
        vault.library.setSetting("a", "b")
        val steps = dieEverywhere(
            "",
            { changePin(GOOD_PIN, "719204") },
            unlock = false,
            judge = { _, finished ->
                val old = runCatching { vault.unlock(GOOD_PIN) }.isSuccess
                assertTrue(!old || !finished)
                if (!old) vault.unlock("719204")
                assertEquals("b", vault.library.setting("a"))
                assertEquals(0, row().wrongPins)
            }
        )
        assertTrue("$steps", steps >= 8)
    }

    @Test
    fun `tidying changes nothing that can be seen, wherever it ends`() = onPhone(5.minutes) {
        fun row(n: Int, label: String = "$n") = PulledRow("row-$n", "row-$n", label, 1, emptyMap())
        val state = PullState(whole = true)
        for (n in 0..30) {
            val blocks = vault.rows.prepare(2L * n + 1, 1, mapOf("list-1" to listOf(row(n))), listOf("row-${n - 5}"))
            vault.db.write { tx ->
                vault.rows.put(tx, blocks)
                Meta.pull.put(tx, state.copy(nextBlock = blocks.next))
            }
        }
        val shown = vault.rows.list("list-1").uuids()
        val steps = dieEverywhere(
            "",
            { rows.tidy() },
            judge = { _, finished ->
                assertEquals(shown, vault.rows.list("list-1").uuids())
                assertEquals(vault.count("blocks"), vault.count("block_indexes"))
                if (finished) assertTrue(vault.count("blocks") < 10)
                vault.rows.tidy()
                assertEquals(shown, vault.rows.list("list-1").uuids())
            }
        )
        assertTrue("$steps", steps >= 20)
    }

    @Test
    fun `an app that dies while it makes its databases makes them the next time`() = onPhone(5.minutes) {
        for (n in 1..100) {
            var left = n
            val databases = JdbcDatabases(phone.folder.resolve("new-$n")) { if (--left <= 0) throw Died() }
            val open: suspend (JdbcDatabases) -> Unit = {
                openRegistry(it).read { tx -> Tables.people.count(tx) }
                openVaultStore(it, "somebody").write { tx -> Meta.chain.put(tx, ChainState(1, "a")) }
            }
            val finished = try {
                open(databases)
                true
            } catch (_: Died) {
                false
            }
            open(JdbcDatabases(phone.folder.resolve("new-$n")))
            if (finished) return@onPhone assertTrue("$n", n > 25)
        }
        error("it never ends")
    }

    @Test
    fun `a wipe that was broken off can be done again`() = onPhone(5.minutes) {
        vault.finish(draftWithFile())
        val steps = dieEverywhere(
            "",
            { forgetKeys() },
            unlock = false,
            judge = { _, finished ->
                assertTrue(row().wrapping == null || !finished)
                vault.forgetKeys()
                store.registry.sweepKeys()
                // Nothing opens the store any more, and what was finished can still be sent.
                assertFails(NOT_FOUND) { vault.unlock(GOOD_PIN) }
                assertEquals(setOf(row().requestKey, "phone/names"), phone.keys.names())
                assertEquals(1L to 1L, vault.count("outbox") to vault.outbox.chain().seq)
            }
        )
        assertTrue("$steps", steps >= 4)
    }
}
