// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.EntryRemoved
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormSession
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
 * People who fill in and correct a record as it comes, thousands of steps of them: closing the app after any of these
 * changes nothing, a correction that changes nothing sends the same record, and a renewed list takes no answer away but
 * a ranking that it adds to. The seeds are fixed, so that a failure can be repeated.
 */
class ReopeningTest {
    /** What the villages need, by village. A list that is renewed over night has others. */
    private fun needs(renewed: Boolean): String {
        val road = if (renewed) "light bridge water" else "light water bus"
        val rows = listOf("pond" to "water school", "road" to road).flatMap { (village, names) ->
            names.split(' ').map { "<item><name>$it</name><village>$village</village></item>" }
        }
        return "<instance id=\"n\"><root>${rows.joinToString("")}</root></instance>"
    }

    private fun from(name: String, nodes: String, kind: String = "select1"): String =
        "<$kind ref=\"/data/$name\"><label>$name</label><itemset nodeset=\"$nodes\"><value ref=\"name\"/>" +
            "<label ref=\"name\"/></itemset></$kind>"

    private val ofVillage = "instance('n')/root/item[village = /data/village]"
    private val people = "/data/home/person[./name != '']"

    private suspend fun form(renewed: Boolean): FormDefinition = SmallForm.load(
        SmallForm.xml(
            "<village/><n/><visit><needs/><need/><price/></visit><consent/><home><rooms/><person jr:template=\"\">" +
                "<name/><row id=\"\"/></person><person><name/><row id=\"\"/></person><room jr:template=\"\"><use/>" +
                "</room><room><use/></room></home><eldest/><order/><total/>",
            input("village") + input("n") + repeat(
                "visit",
                from("visit/needs", ofVillage, "odk:rank") + from("visit/need", ofVillage) + input("visit/price"),
                "jr:count=\"/data/n\""
            ) + input("consent") + "<group ref=\"/data/home\"><label>home</label>" + input("home/rooms") +
                repeat("home/person", input("home/person/name") + newId("odk-new-repeat")) +
                repeat("home/room", input("home/room/use"), "jr:count=\"/data/home/rooms\"") + "</group>" +
                from("eldest", people) + from("order", people, "odk:rank"),
            bind("n", "type=\"int\"") + bind("home/rooms", "type=\"int\"") + bind("visit/price", "type=\"decimal\"") +
                bind("home", "relevant=\"/data/consent = 'yes'\"") + newId("odk-instance-first-load") +
                bind("total", "type=\"decimal\" calculate=\"sum(/data/visit/price)\"") +
                bind("visit/needs", "type=\"odk:rank\"") + bind("order", "type=\"odk:rank\""),
            needs(renewed)
        )
    )

    private fun newId(event: String) = "<setvalue ref=\"/data/home/person/row/@id\" event=\"$event\" value=\"uuid()\"/>"

    /** One thing that a person does, wherever it is possible at this moment. */
    private suspend fun step(chance: Random, session: FormSession) {
        suspend fun give(path: String, answer: Answer?) {
            if (session.question(path).isRelevant) session.answer(path, answer)
        }

        suspend fun words(path: String, vararg texts: String) =
            give(path, texts.random(chance).ifEmpty { null }?.let(Answer::Text))

        suspend fun number(path: String, most: Int) = give(path, Answer.Number(chance.nextInt(most + 1).toDouble()))

        suspend fun entry(path: String): String? {
            val entries = (session.find(path) as RepeatNode).entries.size
            return if (entries == 0) null else "$path[${chance.nextInt(entries) + 1}]"
        }

        suspend fun choose(path: String) {
            val question = session.question(path)
            val values = question.choices.map { it.value }.distinct().shuffled(chance)
            if (values.isEmpty()) return
            val answer = if (question.type == QuestionType.RANK) Answer.Several(values) else Answer.One(values[0])
            give(path, answer)
        }
        val people = session.find("/data/home/person") as RepeatNode
        when (chance.nextInt(13)) {
            0 -> words("village", "pond", "road", "")
            1 -> number("n", 3)
            2 -> words("consent", "yes", "yes", "no")
            3 -> number("/data/home/rooms", 3)
            4, 5 -> entry("/data/visit")?.let { choose("$it/needs") }
            6 -> entry("/data/visit")?.let { choose("$it/need") }
            7 -> entry("/data/visit")?.let { number("$it/price", 9) }
            8 -> entry("/data/home/room")?.let { words("$it/use", "\u09AA\u09DC\u09BE", "\u09AA\u09A1\u09BC\u09BE") }
            9 -> entry("/data/home/person")?.let { words("$it/name", "Asha", "Babul", "Chitra", "Usha", "") }
            10 -> choose(listOf("eldest", "order").random(chance))
            11 -> if (people.isRelevant) session.addEntry(people.id)
            else -> if (people.isRelevant) removeOne(people, chance, session)
        }
    }

    /** Half of the time it was a slip. */
    private suspend fun removeOne(people: RepeatNode, chance: Random, session: FormSession) {
        val person = people.entries.randomOrNull(chance) ?: return
        val before = session.save().xml
        val removed: EntryRemoved = session.removeEntry(person.id)
        if (chance.nextBoolean()) return
        session.putBack(removed.removal)
        assertEquals("undone", answersIn(before), answersIn(session.save().xml))
    }

    private fun answersIn(xml: String) = xml.replace(Regex(" \\S+:narrowed=\"[^\"]*\"| xmlns:obhijatra=\"[^\"]*\""), "")

    private fun withoutIds(xml: String) = xml.replace(Regex("<(instanceID|deprecatedID)>[^<]*</\\1>"), "")

    private fun withoutRankings(xml: String) = answersIn(xml).replace(Regex("<(needs|order)>[^<]*</\\1>"), "")

    @Test
    fun nothingChangesWhenTheAppIsClosedInBetween() = runBlocking<Unit> {
        val forms = listOf(form(renewed = false), form(renewed = true))
        for (seed in 1..SESSIONS) {
            val chance = Random(seed)
            var form = forms[0]
            var session = form.open()
            var mode = SessionMode.NEW
            for (at in 1..STEPS) {
                step(chance, session)
                val draft: Draft = session.save()
                val again = form.open(SessionOptions(mode, draft = draft))
                assertEquals("session $seed, step $at", answersIn(draft.xml), answersIn(again.save().xml))
                // Now and then the person goes on without closing it, or sends it and corrects it.
                if (chance.nextInt(3) > 0) {
                    session.close()
                    session = again
                } else {
                    again.close()
                }
                if (at % RENEWED_AFTER == 0) {
                    val before = session.save()
                    session.close()
                    form = forms.random(chance)
                    session = form.open(SessionOptions(mode, draft = before))
                    val now = session.save().xml
                    assertEquals("session $seed, step $at, renewed", withoutRankings(before.xml), withoutRankings(now))
                }
                if (at % SENT_AFTER == 0) {
                    val record = session.finished().xml
                    session.close()
                    mode = SessionMode.EDIT
                    session = form.open(SessionOptions(mode, record = SavedRecord(record)))
                    val same = session.finished().xml
                    assertEquals("session $seed, step $at, corrected", withoutIds(record), withoutIds(same))
                }
            }
            session.close()
        }
    }

    private companion object {
        const val SESSIONS = 2000
        const val STEPS = 36
        const val SENT_AFTER = 12
        const val RENEWED_AFTER = 7
    }
}
