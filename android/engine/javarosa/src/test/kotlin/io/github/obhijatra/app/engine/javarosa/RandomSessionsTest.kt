// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlin.random.Random
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Many sessions in which anything follows anything: households, their members, and lists that follow both. Whatever the
 * way to a record, what a person takes back must leave no trace, and a draft that is opened again must be the same.
 */
class RandomSessionsTest {
    private fun choose(name: String, nodes: String, kind: String = "select1") = "<$kind ref=\"/data/$name\">" +
        "<label>$name</label><itemset nodeset=\"$nodes\"><value ref=\"name\"/><label ref=\"name\"/></itemset></$kind>"

    /** With [counted], numbers say how many households and members there are. */
    private suspend fun form(counted: Boolean): FormDefinition {
        fun count(rule: String) = if (counted) "jr:count=\"$rule\"" else ""
        val members = input("hh/p/name") + input("hh/p/age") +
            choose("hh/p/friend", "current()/../../p[./name != '' and ./name != current()/../name]") +
            choose("hh/p/helpers", "current()/../../p[./name != '' and ./age &gt; 17]", "select") +
            choose("hh/p/self", "current()/../../p[./age &gt; 17]")
        val household = input("hh/people") + repeat("hh/p", members, count("../people")) +
            choose("hh/head", "current()/../p[./name != '']") +
            choose("hh/size", "instance('sizes')/root/item[most &gt;= count(current()/../p)]") +
            choose("hh/plot", "instance('plots')/root/item[not(selected(join(' ', $OTHERS), name))]")
        val outside = choose("all", "/data/hh/p[./name != '']", "select") +
            choose("size", "instance('sizes')/root/item[most &gt;= /data/total]") +
            "<group ref=\"/data/g\"><label>g</label>" +
            choose("g/one", "/data/hh/p[./name != '' and ./age &gt; 17]") + "</group>"
        return SmallForm.load(
            SmallForm.xml(
                "<households>1</households><hh><people>1</people><p><name/><age/><friend/><helpers/><self/></p>" +
                    "<head/><size/><plot/></hh><total/><all/><size/><asked/><g><one/></g>",
                input("households") + repeat("hh", household, count("/data/households")) + input("asked") + outside,
                listOf("households", "hh/people", "hh/p/age").joinToString("") { bind(it, "type=\"int\"") } +
                    bind("total", "type=\"int\" calculate=\"count(/data/hh/p)\"") +
                    bind("hh/p/self", "type=\"string\" readonly=\"true()\" calculate=\"../name\"") +
                    bind("g", "relevant=\"/data/asked != 'no'\""),
                list("sizes", listOf("one", "few", "many"), listOf(1, 3, 99)) +
                    list("plots", listOf("a", "b", "c", "d"), listOf(1, 1, 1, 1))
            )
        )
    }

    private fun list(id: String, names: List<String>, most: List<Int>) = "<instance id=\"$id\"><root>" +
        names.zip(most).joinToString("") { (name, number) -> "<item><name>$name</name><most>$number</most></item>" } +
        "</root></instance>"

    private class Walk(val form: FormDefinition, val session: FormSession, val random: Random, val counted: Boolean) {
        val steps = ArrayList<String>()

        suspend fun <T> told(what: String, work: suspend () -> T): T {
            steps += what
            return work()
        }

        suspend fun entries(path: String): Int = (session.find(path) as? RepeatNode)?.entries?.size ?: 0

        /** All questions that apply, with their answers and what they offer. */
        suspend fun page(of: FormSession = session): Map<String, String> {
            val found = LinkedHashMap<String, String>()

            suspend fun look(path: String) {
                val question = of.find(path) as? QuestionNode ?: return
                if (!question.isRelevant) return
                val offered = question.choices.filter { !it.isGone }.map { it.value }
                val held = question.written.orEmpty().split(' ').filter { it.isNotEmpty() }
                if (question.type in LISTS) {
                    val strange = held - question.choices.map { it.value }.toSet()
                    assertEquals("$path holds what it does not offer: $steps", emptyList<String>(), strange)
                }
                found[path] = "${question.written} $offered"
            }
            for (name in OUTSIDE) look("/data/$name")
            val households = (of.find("/data/hh") as RepeatNode).entries.size
            for (h in 1..households) {
                for (name in IN_HOUSEHOLD) look("/data/hh[$h]/$name")
                val people = (of.find("/data/hh[$h]/p") as RepeatNode).entries.size
                for (p in 1..people) for (name in OF_PERSON) look("/data/hh[$h]/p[$p]/$name")
            }
            return found
        }

        suspend fun change(path: String, value: Answer?) =
            told("$path = $value") { session.setAnswer(session.question(path).id, value) }

        /** What is changed and changed back at once leaves no trace. */
        suspend fun forthAndBack(path: String, value: Answer?, old: Answer?) {
            val before = page()
            change(path, value)
            change(path, old)
            assertEquals("back again: $steps", before, page())
        }

        suspend fun text(path: String, value: Answer?) {
            val old = session.question(path).answer
            if (random.nextInt(4) == 0) forthAndBack(path, value, old) else change(path, value)
        }

        suspend fun answer(path: String) {
            val question = session.find(path) as? QuestionNode ?: return
            val offered = question.choices.map { it.value }
            if (!question.isRelevant || offered.isEmpty()) return
            val one = Answer.One(offered.random(random))
            val several = Answer.Several(offered.filter { random.nextBoolean() })
            change(path, if (question.type == QuestionType.SELECT_ONE) one else several)
        }

        suspend fun moreOrLess(repeat: String, number: String) {
            val now = entries(repeat)
            if (counted) {
                val old = Answer.Number(now.toDouble())
                if (now > 0 && random.nextInt(3) == 0) return forthAndBack(number, Answer.Number(now - 1.0), old)
                change(number, Answer.Number(random.nextInt(4).toDouble()))
            } else if (now < 2 || random.nextBoolean()) {
                if (now < 4) told("add $repeat") { session.addEntry((session.find(repeat) as RepeatNode).id) }
            } else {
                val entry = (session.find(repeat) as RepeatNode).entries[random.nextInt(now)]
                val before = page()
                val removal = told("remove ${entry.path}") { session.removeEntry(entry.id).removal }
                if (random.nextInt(3) == 0) return
                told("undo") { session.putBack(removal) }
                assertEquals("undo: $steps", before, page())
            }
        }

        suspend fun step() {
            val hh = "/data/hh[${1 + random.nextInt(maxOf(entries("/data/hh"), 1))}]"
            val p = "$hh/p[${1 + random.nextInt(maxOf(entries("$hh/p"), 1))}]"
            if (session.find("$p/name") == null) return moreOrLess("/data/hh", "/data/households")
            when (random.nextInt(14)) {
                0, 1, 2 -> text("$p/name", NAMES.random(random)?.let { Answer.Text(it) })
                3 -> text("$p/age", Answer.Number(listOf(5.0, 30.0, 40.0).random(random)))
                4 -> text("/data/asked", Answer.Text(listOf("yes", "no").random(random)))
                5, 6 -> answer("$p/friend")
                7 -> answer("$p/helpers")
                8 -> answer("$hh/${listOf("head", "size", "plot").random(random)}")
                9, 10 -> answer("/data/${listOf("all", "size", "g/one").random(random)}")
                11, 12 -> moreOrLess("$hh/p", "$hh/people")
                else -> moreOrLess("/data/hh", "/data/households")
            }
        }

        suspend fun opensTheSame() {
            val now = page()
            form.open(SessionOptions(draft = session.save())).use {
                assertEquals("opened again: $steps", now, page(it))
            }
            val finished = (session.finalise() as? FinaliseResult.Ready)?.record ?: return
            form.open(SessionOptions(mode = SessionMode.EDIT, record = SavedRecord(finished.xml))).use {
                assertEquals("corrected: $steps", now, page(it))
            }
        }
    }

    private fun walk(seed: Int, counted: Boolean) = runBlocking<Unit> {
        val form = form(counted)
        form.open().use { session ->
            val walk = Walk(form, session, Random(seed), counted)
            repeat(STEPS) {
                walk.step()
                walk.opensTheSame()
            }
        }
    }

    @Test
    fun entriesByHand() = repeat(SESSIONS) { walk(it, counted = false) }

    @Test
    fun entriesByNumber() = repeat(SESSIONS) { walk(it, counted = true) }

    private companion object {
        const val SESSIONS = 20
        const val STEPS = 25
        const val OTHERS = "/data/hh[position() != position(current()/..)]/plot"
        val LISTS = setOf(QuestionType.SELECT_ONE, QuestionType.SELECT_MULTIPLE)
        val NAMES = listOf("Asha", "Babul", "Chitra", "Dipu", "Ash", null)
        val OUTSIDE = listOf("households", "total", "all", "size", "asked", "g/one")
        val IN_HOUSEHOLD = listOf("people", "head", "size", "plot")
        val OF_PERSON = listOf("name", "age", "friend", "helpers", "self")
    }
}
