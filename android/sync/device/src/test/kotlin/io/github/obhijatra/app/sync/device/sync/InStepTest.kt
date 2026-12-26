// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.json
import kotlin.random.Random
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private const val STORIES = 6
private const val STEPS = 250

/**
 * What the app keeps in memory says the same as its files after a long story in which people, the office and the
 * server do everything that they can do to records and lists. StormTest does the same with bad luck.
 */
class InStepTest {
    /** One story. The same seed gives the same one, as far as IDs do not matter. */
    private class Story(private val f: Field, private val seed: Int) {
        private val dice = Random(seed)
        private val trees = mutableListOf(OAK)

        /** How often each thing happened. */
        val done = sortedMapOf<String, Int>()

        suspend fun play() {
            repeat(STEPS) { step ->
                val what = steps.keys.random(dice)
                f.engine.used()
                f.quiet()
                if (!f.vault.unlocked.value && what != "phone") f.vault.unlock(GOOD_PIN)
                if (steps.getValue(what)()) done.merge(what, 1, Int::plus)
                val message = "seed $seed, step $step: $what"
                // A store that was open for too long locks now, and not in the middle of the look at it.
                f.quiet()
                f.assertLedgerInStep(message)
                if (dice.nextInt(12) == 0 && f.vault.unlocked.value) f.assertSameWhenReadAgain(message, "list-1")
            }
            f.quiet()
            f.vault.unlock(GOOD_PIN)
            f.assertSameWhenReadAgain("seed $seed", "list-1")
            f.assertStateInStep("seed $seed")
        }

        /** Each does something, or gives false if there is nothing that it could do now. */
        private val steps: Map<String, suspend () -> Boolean> = mapOf(
            "new tree" to { register() },
            "visit" to { visit(corrects = null) },
            "correction" to { any(State.WAITING, State.SENT) { it.mayCorrect }?.let { visit(it.id) } ?: false },
            "draft" to { f.draft("new") { newTree(uuid(), "Fig", "1") }.let { true } },
            "save" to { with(State.DRAFT) { f.vault.records.save(it, Answers("<data/>", "Tree ${dice.nextInt()}")) } },
            "discard" to { with(State.DRAFT) { f.vault.records.discard(it) } },
            "retry" to { with(State.ATTENTION) { f.engine.retry(it) } },
            "send now" to { f.sync().let { true } },
            "phone" to { phone() },
            "server" to { server() },
            "review" to { review() },
            "server's list" to { change() },
            "wait" to { f.pass(dice.nextLong(20 * MINUTES)).let { true } }
        )

        private suspend fun any(vararg states: State, fits: (RecordSummary) -> Boolean) =
            f.vault.records.list(*states).filter(fits).randomOrNull(dice)

        private suspend fun with(state: State, work: suspend (id: String) -> Unit): Boolean =
            any(state) { true }?.let { work(it.id) } != null

        private suspend fun register(): Boolean {
            val tree = uuid().also(trees::add)
            f.record("new") { newTree(tree, "Tree ${trees.size}", "${dice.nextInt(9)}") }
            return true
        }

        private suspend fun visit(corrects: String?): Boolean {
            val tree = trees.random(dice)
            val row = f.vault.rows.row("list-1", tree) ?: return false
            val shown = ShownRow("${row.version}", "${row.trunk}".takeIf { row.trunk > 0 }.orEmpty(), "b")
            f.record("visit", corrects = corrects) { visit(tree, "${dice.nextInt(99)}", shown) }
            return true
        }

        private suspend fun phone(): Boolean {
            when (dice.nextInt(9)) {
                0 -> f.vault.lock()
                1 -> f.reopen(unlock = dice.nextBoolean())
                2 -> f.vault.trim()
                3 -> f.phone.sleep(dice.nextLong(20 * DAYS)).also { f.quiet() }
                4 -> f.line = noNetwork
                else -> f.direct()
            }
            return true
        }

        private fun server(): Boolean {
            val packages = f.server.packages
            when (dice.nextInt(14)) {
                0 -> packages.reject = { "bad_content" }

                1 -> packages.reject = { "unknown_form" }

                2 -> packages.quarantine = { "late" }

                3 -> packages.fail = { "busy" }

                4 -> packages.lists = { if (it.instance.hashCode() % 2 == 0) "waiting" else "done" }

                5 -> f.server.order("c-${dice.nextInt()}", """{"type":"resend","since":0}""")

                6 -> f.server.startAgain { kind, _ -> kind == "submission" && dice.nextInt(4) == 0 }

                else -> {
                    packages.reject = { null }
                    packages.quarantine = { null }
                    packages.fail = { null }
                    packages.lists = { "done" }
                }
            }
            return true
        }

        /** The office decides about a record, or deletes it. */
        private fun review(): Boolean {
            val instance = f.server.packages.records.keys.randomOrNull(dice) ?: return false
            when (dice.nextInt(5)) {
                0 -> f.server.delete("submission", f.server.packages.itemOf(instance))
                1 -> f.server.review(instance, "has_issues", """{"may_edit":true,"note":"Please look again"}""")
                2 -> f.server.review("uuid:elsewhere-$instance", "received")
                3 -> f.server.review(instance, "approved", """{"lists":"done"}""")
                else -> f.server.review(instance, "received", """{"lists":"waiting"}""")
            }
            return true
        }

        /** Somebody else has changed the list on the server. */
        private fun change(): Boolean {
            val tree = trees.random(dice)
            if (dice.nextInt(6) == 0) f.server.delete("entity", "id-of-$tree") else f.server.putTree(tree, dice)
            return true
        }
    }

    /** Plays one story and says how often what happened in it. */
    private fun play(seed: Int): Map<String, Int> {
        val done = sortedMapOf<String, Int>()
        atWork({ offerTrees(Random(seed)) }, timeout = 5.minutes) {
            Story(this, seed).also { it.play() }.done.let(done::putAll)
            records().groupingBy { it.state.name }.eachCountTo(done)
        }
        return done
    }

    @Test
    fun `long stories of trees and visits`() {
        val done = (1..STORIES).map(::play)
        for (what in done.flatMap { it.keys }.toSet() + State.entries.map { it.name }) {
            assertTrue("$what: $done", done.sumOf { it[what] ?: 0 } >= STORIES)
        }
    }

    @Test
    fun `a store that goes over into another one`() = atWork({ offerTrees(Random(1)) }) {
        line = noNetwork
        val waiting = record("new") { newTree(PALM, "Palm", "3") }
        val draft = draft("new")
        direct()
        server.packages.fail = { "busy" }
        val old = engine
        join(account)
        val own = engine
        record("visit") { visit(OAK, "14") }

        suspend fun look(message: String) {
            for (one in listOf(old, own)) {
                engine = one
                assertLedgerInStep(message)
                if (vault.unlocked.value) assertSameWhenReadAgain(message, "list-1")
            }
        }
        look("before")
        bringOver(old.vault.person)
        look("moved")
        assertEquals(
            setOf(waiting.id, draft.id),
            records().map { it.id }.toSet().intersect(setOf(waiting.id, draft.id))
        )
        // The old device hands it in, and the new store hears of it.
        server.packages.fail = { null }
        for (n in 1..3) {
            pass(4 * MINUTES)
            engine = own
            assertLedgerInStep("sent, $n")
            assertSameWhenReadAgain("sent, $n", "list-1")
        }
        assertEquals(State.SENT, summary(waiting.id).state)
        assertStateInStep("at the end")
    }

    @Test
    fun `a record shows that its bytes are on their way, and only for as long`() = atWork {
        var seen: RecordProgress.State? = null
        line = noNetwork
        val made = listOf(record(), record())
        direct()
        between { next ->
            { request ->
                if ("packages" in request.url) {
                    pass(1000)
                    seen = progress(made.first().id)?.state
                }
                next(request)
            }
        }
        pass(10 * MINUTES)
        assertEquals(RecordProgress.State.SENDING, seen)
        assertEquals(emptyMap<String, RecordProgress>(), state.progress)
    }
}

/** A list of trees, and two forms that change it. */
private fun MadeUpServer.offerTrees(dice: Random) {
    val list = """{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name","height"]}"""
    put("list", "list-1", json(list))
    putTree(OAK, dice)
    addForm("new", """{"name":"New tree"}""", newTreeForm)
    addForm("visit", """{"name":"Visit a tree"}""", visitForm)
}

/** The next version of a tree, as somebody else has changed it. */
private fun MadeUpServer.putTree(tree: String, dice: Random) {
    val version = (item("entity", "id-of-$tree")?.get("version").asSize() ?: 0) + 1
    val data = """{"tree_name":"Tree","height":"${dice.nextInt(99)}"}"""
    val row = """{"list":"list-1","uuid":"$tree","label":"Tree of others","version":$version,"owner":"","data":$data}"""
    put("entity", "id-of-$tree", json(row))
}
