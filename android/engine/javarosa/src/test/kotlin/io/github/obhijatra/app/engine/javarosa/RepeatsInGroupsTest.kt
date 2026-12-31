// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

/** A survey in sections: the households and the people in them are repeats, and each can stand in a group. */
class RepeatsInGroupsTest {
    private class Form(val definition: FormDefinition, val households: String, val people: String)

    /** [outer] and [inner] are the groups around the two repeats, or empty. */
    private suspend fun form(outer: String, inner: String, isCounted: Boolean): Form {
        val households = "${outer}hh"
        val people = "$households/${inner}p"

        fun within(groups: String, inside: String) =
            groups.split('/').filter(String::isNotEmpty).foldRight(inside) { name, all -> "<$name>$all</$name>" }

        fun grouped(at: String, groups: String, body: String): String {
            if (groups.isEmpty()) return body
            val name = groups.substringBefore('/')
            val more = grouped("$at$name/", groups.substringAfter('/'), body)
            return "<group ref=\"/data/$at$name\"><label>$name</label>$more</group>"
        }

        fun household(mark: String, template: String) = "<hh$mark><n/>${within(inner, "$template<p><name/></p>")}</hh>"
        val template = " jr:template=\"\""
        val record = household(template, "<p$template><name/></p>") + household("", "")
        val count = if (isCounted) "jr:count=\"/data/$households/n\"" else ""
        val person = grouped("$households/", inner, repeat(people, input("$people/name"), count))
        val body = grouped("", outer, repeat(households, input("$households/n") + person))
        val definition =
            SmallForm.load(SmallForm.xml(within(outer, record), body, bind("$households/n", "type=\"int\"")))
        return Form(definition, "/data/$households", people.removePrefix(households))
    }

    private suspend fun FormSession.repeat(path: String) = find(path) as RepeatNode

    private suspend fun FormSession.people(form: Form): List<List<String?>> =
        repeat(form.households).entries.indices.map { i ->
            val people = "${form.households}[${i + 1}]${form.people}"
            repeat(people).entries.indices.map { question("$people[${it + 1}]/name").written }
        }

    private suspend fun FormSession.name(form: Form, household: Int, person: Int, name: String) =
        answer("${form.households}[$household]${form.people}[$person]/name", Answer.Text(name))

    /** One more person in this household, by the button or by the number. */
    private suspend fun FormSession.another(form: Form, household: Int, isCounted: Boolean) {
        val place = "${form.households}[$household]"
        val people = repeat("$place${form.people}")
        if (isCounted) {
            answer("$place/n", Answer.Number(people.entries.size + 1.0))
        } else {
            addEntry(people.id)
        }
    }

    private val expected = listOf(listOf("Asha", "Babul", "Chitra"), listOf("Dipu", "Eva"))

    private suspend fun fillIn(session: FormSession, form: Form, isCounted: Boolean) {
        if (isCounted) session.another(form, 1, true)
        session.name(form, 1, 1, "Asha")
        session.another(form, 1, isCounted)
        session.name(form, 1, 2, "Babul")
        session.addEntry(session.repeat(form.households).id)
        if (isCounted) session.another(form, 2, true)
        session.name(form, 2, 1, "Dipu")
        session.another(form, 2, isCounted)
        session.name(form, 2, 2, "Eva")
        session.another(form, 1, isCounted)
        session.name(form, 1, 3, "Chitra")
    }

    private suspend fun peopleCanBeAdded(outer: String, inner: String, isCounted: Boolean) {
        val title = "households in \"$outer\", people in \"$inner\", counted: $isCounted"
        val form = form(outer, inner, isCounted)
        val (draft, record) = form.definition.open().use { session ->
            fillIn(session, form, isCounted)
            assertEquals(title, expected, session.people(form))
            session.save() to session.finished()
        }
        val corrected = SessionOptions(SessionMode.EDIT, record = SavedRecord(record.xml))
        for (options in listOf(SessionOptions(draft = draft), corrected)) {
            form.definition.open(options).use { session ->
                assertEquals(title, expected, session.people(form))
                session.another(form, 2, isCounted)
                assertEquals(title, expected[1] + null, session.people(form)[1])
            }
        }
    }

    @Test
    fun peopleCanBeAddedToEveryHousehold() = runBlocking<Unit> {
        for (outer in listOf("", "g/", "g/h/")) {
            for (inner in listOf("", "s/")) {
                peopleCanBeAdded(outer, inner, isCounted = true)
                peopleCanBeAdded(outer, inner, isCounted = false)
            }
        }
    }
}
