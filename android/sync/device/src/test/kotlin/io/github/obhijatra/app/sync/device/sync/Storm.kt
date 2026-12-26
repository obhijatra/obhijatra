// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.PIECE
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.Tables
import java.io.IOException
import kotlin.math.abs
import kotlin.random.Random
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.withTimeoutOrNull
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue

/**
 * Days of bad luck: lines are cut in the middle of an answer, requests arrive twice or hours later, the app dies,
 * the disk is full, the server restarts, and somebody sets the clock back. The same seed gives the same story.
 */
internal class Storm(private val f: Field, private val seed: Int) {
    private class Expected(
        val id: String,
        val instance: String,
        val xml: String,
        /** The names of its files and the hashes of what is in them. */
        val files: Map<String, String>
    ) {
        /** finalise() has said that the record is safe. */
        var isPromised = false
    }

    private val dice = Random(seed)
    private val looks = Random(seed)
    private val who = f.person
    private val made = mutableListOf<Expected>()
    private val drafts = mutableMapOf<String, String>()
    private val late = mutableListOf<HttpRequest>()

    /** Switches all bad luck off. */
    private var isCalm = false
    private var clockOffBy = 0L

    /** How often each kind of bad luck struck, to see that a story is not a quiet one. */
    val struck = sortedMapOf<String, Int>()
    val records get() = made.size

    private fun chance(p: Double) = dice.nextDouble() < p

    private fun strikes(what: String, p: Double): Boolean =
        (!isCalm && chance(p)).also { if (it) struck[what] = (struck[what] ?: 0) + 1 }

    suspend fun play(records: Int) {
        f.between { next -> { r -> unreliable(r, next) } }
        f.server.packages.fail = { if (strikes("busy", 0.05)) "busy" else null }
        jinx()
        while (made.size < records) {
            event()
            check()
            checkMemory()
        }
        end()
    }

    /** At every step the app has a small chance to die, or to find the disk full. */
    private fun jinx() {
        f.killer = { strikes("death", 0.002) }
        f.isDiskFull = { strikes("full disk", 0.002) }
    }

    private suspend fun unreliable(r: HttpRequest, next: Line): Reply {
        if (f.phone.network.facts.value.offline) throw IOException("no network")
        if (isCalm || chance(0.6)) return next(r)
        val kind = dice.nextInt(11)
        struck.merge("line $kind", 1, Int::plus)
        return when (kind) {
            0 -> throw IOException("connection reset")

            // The answer is lost after the server has done its work.
            1 -> next(r).let { throw IOException("connection reset") }

            // The network repeats the request.
            2 -> next(r).also { next(r).status }

            // The request arrives long after the phone has given up.
            3 -> {
                late += r
                if (chance(0.5)) throw IOException("connection reset") else awaitCancellation()
            }

            4 -> answer(500)

            5 -> answer(503, headers = mapOf("Retry-After" to "${dice.nextInt(600)}"))

            6 -> answer(429, headers = mapOf("Retry-After" to "5"))

            7 -> answer(200, "<html>Please sign in</html>")

            8 -> f.server.forgetNonces().let { next(r) }

            // The answer breaks off, or stops for ever, at any byte.
            9 -> next(r).let { it.cut(dice.nextInt(it.body.size + 1), stalls = chance(0.5)) }

            else -> f.server.packages.forgetPieces().let { next(r) }
        }
    }

    private suspend fun event() {
        if (f.isDead) return reopen()
        when (dice.nextInt(13)) {
            0, 1, 2, 3 -> record()

            4 -> draft()

            5 -> f.pass(dice.nextLong(MINUTES))

            6 -> f.pass(dice.nextLong(15 * MINUTES))

            7 -> attempt { f.sync() }

            8 -> reopen()

            9 -> attempt { f.vault.lock() }

            10 -> {
                val id = listOf("wifi-1", "mobile", "village").random(dice)
                f.networkChanged(NetworkFacts(offline = chance(0.3), metered = id == "mobile", id = id))
            }

            11 -> clock()

            else -> if (late.isNotEmpty()) deliver(late.removeAt(dice.nextInt(late.size)))
        }
    }

    /** Somebody sets the clock back or forward. The server has its own. */
    private fun clock() {
        val by = dice.nextLong(-5 * DAYS, 5 * DAYS)
        if (abs(clockOffBy + by) > 12 * DAYS) return
        struck.merge(if (by < 0) "clock back" else "clock forward", 1, Int::plus)
        f.phone.setClock(by)
        f.server.ahead -= by
        clockOffBy += by
    }

    private fun deliver(r: HttpRequest) = f.server.handle(r).status.let { }

    /** Does something in the app. It may die of it, and the disk may be full; nothing else may happen. */
    private suspend fun attempt(work: suspend () -> Unit) {
        try {
            val done = withTimeoutOrNull(DAYS) { work() }
            assertTrue("seed $seed: something never ends", done != null || f.isDead)
        } catch (_: Died) {
            // The next event is that it is opened again.
        } catch (e: DeviceError) {
            if (!e.isCode(Code.STORAGE_FULL, Code.LOCKED)) throw e
        }
    }

    private suspend fun reopen() {
        var isOpen = false
        while (!isOpen) {
            f.die()
            jinx()
            if (strikes("reboot", 0.2)) f.phone.reboot()
            f.phone.sleep(dice.nextLong(60 * MINUTES))
            attempt {
                f.start(who, unlock = false)
                isOpen = true
            }
        }
    }

    /** Opens the store. False if the app died of it. */
    private suspend fun isUnlocked(): Boolean {
        for (n in 1..5) if (!f.isDead && !f.vault.unlocked.value) attempt { f.vault.unlock(GOOD_PIN) }
        return !f.isDead && f.vault.unlocked.value
    }

    private suspend fun record() {
        if (!isUnlocked()) return
        val files = List(dice.nextInt(4)) { "$it.jpg" to dice.nextBytes(SIZES.random(dice)) }.toMap() +
            if (chance(0.03)) mapOf("video.mp4" to dice.nextBytes(1_500_000)) else emptyMap()
        val xml = "<data>${dice.nextInt()}${if (chance(0.03)) "x".repeat(900_000) else ""}</data>"
        val earlier = if (chance(0.2)) made.randomOrNull(dice) else null
        val form = listOf("form-1", "form-1", "by-hand").random(dice)
        attempt {
            val known = earlier?.let { f.vault.records.open(it.id).summary }?.takeIf { it.mayCorrect }
            val draft = f.draft(known?.form ?: form, files = files, corrects = known?.id) { xml }
            // A correction has the files of the record it corrects, whether they go again or not.
            val all = (if (known != null) earlier.files else emptyMap()) + files.mapValues { sha256(it.value) }
            val expected = Expected(draft.id, draft.instance, xml, all)
            made += expected
            f.engine.finalise(draft.id)
            expected.isPromised = true
        }
    }

    private suspend fun draft() {
        if (!isUnlocked()) return
        val xml = "<draft>${dice.nextInt()}</draft>"
        attempt {
            val draft = f.draft()
            f.vault.records.save(draft.id, Answers(xml, "A draft"))
            drafts[draft.id] = xml
        }
    }

    /** What must be true at every moment, read from the files. */
    private suspend fun check() = f.look(who) { tx ->
        val stored = f.server.packages.stored
        assertEquals("seed $seed: a record arrived twice", stored.toSet().size, stored.size)
        val rows = Tables.records.all(tx).associateBy { it.id }
        val outbox = Tables.outbox.all(tx)
        val waiting = outbox.map { it.instance }.toSet()
        for (r in made) {
            val state = rows[r.id]?.state
            val now = "seed $seed: ${r.id} is $state"
            if (r.isPromised) assertTrue(now, state == RecordState.FINAL || state == RecordState.SENT)
            assertEquals("$now, waiting", state == RecordState.FINAL, r.instance in waiting)
            if (state == RecordState.SENT) assertTrue("$now, but not there", r.instance in f.server.packages.records)
            if (state == RecordState.DRAFT) assertTrue("$now, but there", r.instance !in f.server.packages.records)
        }
        for (p in outbox) {
            val pieces = Tables.sealed.of(tx, p.bytes).groupingBy { it.first().toInt() }.eachCount()
            val needed = p.parts.withIndex().associate { (i, part) -> i to ((part.size + PIECE - 1) / PIECE).toInt() }
            assertEquals("seed $seed: sealed bytes of ${p.record}", needed, pieces)
        }
    }

    /** What the app has in memory is what is in the files, however it got there. It decides nothing in the story. */
    private suspend fun checkMemory() {
        if (f.isDead) return
        f.assertLedgerInStep("seed $seed")
        // Seldom, so that most changes add up for a while.
        if (f.vault.unlocked.value && looks.nextInt(20) == 0) f.assertSameWhenReadAgain("seed $seed")
    }

    /** The bad luck ends. Now everything must arrive by itself, or at the press of a button. */
    private suspend fun end() {
        isCalm = true
        late.forEach(::deliver)
        f.networkChanged(NetworkFacts(offline = false, metered = false, id = "office"))
        reopen()
        assertTrue(isUnlocked())
        val left = f.vault.records.list(State.DRAFT).map { it.id }.toSet()
        for ((id, xml) in drafts) {
            assertTrue("seed $seed: a draft is lost", id in left)
            assertEquals("seed $seed", xml, f.vault.records.open(id).answers.xml)
        }
        // Finishing these failed before; the person tries again.
        for (r in made.filter { it.id in left }) f.engine.finalise(r.id)
        f.sync()
        check()
        f.state.run {
            assertEquals("seed $seed: $this", 0 to 0, unsent to attention)
            assertNull("seed $seed", error)
        }
        assertEquals("seed $seed", made.map { it.instance }.toSet(), f.server.packages.records.keys)
        for (r in made) {
            val got = f.server.packages.records.getValue(r.instance)
            assertEquals("seed $seed", r.xml, got.xml)
            assertEquals("seed $seed", r.files, got.files.associate { it.name to sha256(it.bytes) })
            assertEquals("seed $seed", State.SENT, f.summary(r.id).state)
        }
        assertTrue("seed $seed", f.look(who) { Tables.sealed.files(it) }.isEmpty())
        f.assertLedgerInStep("seed $seed")
        f.assertSameWhenReadAgain("seed $seed")
        f.assertStateInStep("seed $seed")
    }

    private companion object {
        val SIZES = listOf(0, 10, 5000, 60_000)
    }
}
