// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** To ask for one value alone gives the same as going through the whole list, whatever its filter. */
class RowsByValueTest {
    private val people = (1..PEOPLE).joinToString("") {
        "<p><name>${it % 9}</name><age>${it * 3}</age><pick>1</pick></p>"
    }

    /** Two rows have the value 4, and one has none. */
    private val rows = listOf("0", "1", "2", "3", "4", "4", "5", "", "x y").mapIndexed { i, name -> name to i * 5 }
    private val written = "<instance id=\"l\"><root>" +
        rows.joinToString("") { (name, least) -> "<item><name>$name</name><least>$least</least></item>" } +
        "</root></instance>"
    private val file = rows.joinToString("", "name,least\n") { (name, least) -> "$name,$least\n" }

    private fun check(nodes: String, lists: String = "") = runBlocking<Unit> {
        val choose = "<select1 ref=\"/data/p/pick\"><label>pick</label>" +
            "<itemset nodeset=\"$nodes\"><value ref=\"name\"/><label ref=\"name\"/></itemset></select1>"
        val xml = SmallForm.xml(
            "<limit>20</limit><p><name/><age/><pick/></p>",
            input("limit") + repeat("p", input("p/name") + input("p/age") + choose),
            SmallForm.bind("p/age", "type=\"int\""),
            lists
        )
        val document = Xml.read(xml.toByteArray(), FormErrorCode.FORM_NOT_XML)
        EngineDispatcher.run {
            val form = FormReader(document, ListFiles { file.byteInputStream() }).read()
            form.watch.deadline.startStep(isWholeForm = true)
            val model = FormModel(form, isForViewing = false, lastSaved = null)
            val record = "<data id=\"test\" version=\"1\"><limit>20</limit>$people</data>"
            RecordReader(model.instance, form.fields).read(RecordReader.parse(record, form.id))
            model.workOutAll()
            compare(nodes, model)
        }
    }

    private fun compare(nodes: String, model: FormModel) {
        val question = model.form.layout.all().filterIsInstance<QuestionItem>().first { it.ref == "/data/p/pick" }
        val lists = ChoiceLists(model, Wordings(model), chance = 1)
        val places = model.nodesAt(Places.refOf(question.ref)).map { it.ref }
        assertEquals(PEOPLE, places.size)
        val whole = places.map { at -> VALUES.filter { it in lists.of(question, at).values } }
        val alone = lists.whileNothingChanges {
            places.map { at -> lists.of(question, at).let { list -> VALUES.filter { it in list } } }
        }
        assertEquals(nodes, whole, alone)
        assertTrue("$nodes must offer something, and not all", whole.any { it.isNotEmpty() && it != VALUES })
    }

    private val filters = listOf(
        "",
        "[least &lt; current()/../age]",
        "[least &lt; /data/limit]",
        "[not(name = /data/p/name)]",
        "[count(/data/p[pick = current()/name]) = 0]",
        "[position() &lt; 4]",
        "[position() = current()/../age div 3]",
        "[position() &gt; 3][position() &lt; 3]",
        "[least &gt; 9][position() &lt; 3]",
        "[2]",
        "[name = 4 and least &gt; 22]",
        "[least &lt; current()/../age][name != '1']"
    )

    @Test
    fun rowsOfTheForm() = filters.forEach { check("instance('l')/root/item$it", written) }

    @Test
    fun rowsOfAFile() = filters.forEach {
        check("instance('l')/root/item$it", "<instance id=\"l\" src=\"jr://file-csv/l.csv\"/>")
    }

    @Test
    fun entriesOfTheRecord() = listOf(
        "[name != '']",
        "[age &gt; 17 and name != current()/../name]",
        "[position() &lt; 4]",
        "[position() != position(current()/..)]",
        "[age &gt; 9][position() &lt; 3]",
        "[3]"
    ).forEach { check("/data/p$it") }

    private companion object {
        const val PEOPLE = 14
        val VALUES = (0..9).map { "$it" } + listOf("x y", "y", "")
    }
}
