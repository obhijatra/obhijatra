// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormFiles

/** A made-up survey of 500 questions with a list of 10,000 villages, to measure with. Nothing in it is a real place. */
internal object LargeForm {
    const val QUESTIONS = 500
    const val VILLAGES = 10_000
    private const val IN_SECTION = 10
    private const val UNIONS = 100
    private const val SECTIONS = QUESTIONS / IN_SECTION

    /** `village_00042,Village 42,union_42,317` */
    private val villages: ByteArray = buildString {
        append("name,label,parent,people\n")
        for (i in 0 until VILLAGES) {
            append("village_").append(i.toString().padStart(5, '0')).append(",Village ").append(i)
            append(",union_").append(i % UNIONS).append(',').append(100 + i % 900).append('\n')
        }
    }.toByteArray()

    val files = FormFiles { name -> villages.inputStream().takeIf { name == "villages.csv" } }

    private val listModel = buildString {
        append("<instance id=\"villages\" src=\"jr://file-csv/villages.csv\"/>")
        append("<instance id=\"unions\"><root>")
        for (i in 0 until UNIONS) append("<item><name>union_$i</name><label>Union $i</label></item>")
        append("</root></instance>")
    }

    /**
     * The first section asks for a union, a village in it and a village out of all of them. The others are questions
     * of every common type, with rules between them, a total for each section and one for the form.
     */
    val xml: String = SmallForm.xml(
        data = (0 until SECTIONS).joinToString("", postfix = "<people/><total/>") { s ->
            val fields = (0 until IN_SECTION).joinToString("") { "<q$it/>" }
            "<s$s>$fields<sum/></s$s>"
        },
        body = (0 until SECTIONS).joinToString("") { s ->
            // Half of the sections show their questions together.
            val looks = if (s % 2 == 1) " appearance=\"field-list\"" else ""
            val inside = (0 until IN_SECTION).joinToString("") { control(s, it) }
            "<group ref=\"/data/s$s\"$looks><label>Section $s of <output value=\"/data/s0/q1\"/></label>$inside</group>"
        },
        binds = (0 until SECTIONS).joinToString("") { s ->
            (0 until IN_SECTION).joinToString("") { bind(s, it) } +
                SmallForm.bind("s$s/sum", "type=\"decimal\" calculate=\"${sumOf(s)}\"")
        } + totals(),
        model = listModel
    )

    private fun totals(): String {
        val all = (0 until SECTIONS).joinToString(" + ") { "/data/s$it/sum" }
        val people = "pulldata('villages', 'people', 'name', /data/s0/q1)"
        return SmallForm.bind("people", "type=\"int\" calculate=\"$people\"") +
            SmallForm.bind("total", "type=\"decimal\" calculate=\"$all\"")
    }

    private fun sumOf(section: Int): String =
        if (section == 0) "0" else "coalesce(/data/s$section/q1, 0) + coalesce(/data/s$section/q3, 0)"

    private fun bind(section: Int, question: Int): String {
        val here = "/data/s$section"
        val rules = when (question) {
            1 -> if (section == 0) "" else "constraint=\". &gt;= 0 and . &lt;= 120\" required=\"true()\""
            4 -> "relevant=\"$here/q1 &gt; 2\""
            5 -> "relevant=\"$here/q2 = 'a'\" required=\"$here/q1 &gt; 100\""
            7 -> "constraint=\"string-length(.) &lt; 100\""
            else -> ""
        }
        val type = when (question) {
            1 -> if (section == 0) "string" else "int"
            3 -> "decimal"
            4 -> "date"
            else -> "string"
        }
        return SmallForm.bind("s$section/q$question", "type=\"$type\" $rules")
    }

    private fun control(section: Int, question: Int): String {
        val ref = "/data/s$section/q$question"
        val label = "<label>Question $question of section $section</label>"
        val items = listOf("a", "b", "c", "d", "e").joinToString("") {
            "<item><label>Choice $it</label><value>$it</value></item>"
        }
        return when {
            section == 0 && question == 0 -> "<select1 ref=\"$ref\">$label${itemset("unions", "")}</select1>"

            section == 0 && question == 1 ->
                "<select1 ref=\"$ref\">$label${itemset("villages", "[parent = /data/s0/q0]")}</select1>"

            section == 0 && question == 2 ->
                "<select1 ref=\"$ref\" appearance=\"autocomplete\">$label${itemset("villages", "")}</select1>"

            question == 2 || question == 8 -> "<select1 ref=\"$ref\">$label$items</select1>"

            question == 6 -> "<select ref=\"$ref\">$label$items</select>"

            else -> "<input ref=\"$ref\">$label</input>"
        }
    }

    private fun itemset(list: String, filter: String): String =
        "<itemset nodeset=\"instance('$list')/root/item$filter\"><value ref=\"name\"/><label ref=\"label\"/></itemset>"
}
