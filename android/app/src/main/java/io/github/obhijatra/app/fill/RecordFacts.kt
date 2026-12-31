// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import android.content.Context
import android.util.Xml
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.QuestionType
import java.io.StringReader
import org.xmlpull.v1.XmlPullParser

private const val LONGEST = 80

/** What a record says about itself, read in one pass, as records can be long. */
internal class RecordFacts(
    val instance: String,
    /** What the form calls it, or "". */
    val name: String,
    /** The first answer in words, or "". */
    val firstAnswer: String
) {
    companion object {
        /** @param texts the fields of the questions that are answered in words, such as `hh/name`. */
        fun of(xml: String, texts: Set<String>): RecordFacts {
            val parser = Xml.newPullParser()
            // The names of the parts tell enough, and a draft need not say what their prefixes stand for.
            parser.setFeature(XmlPullParser.FEATURE_PROCESS_NAMESPACES, false)
            parser.setInput(StringReader(xml))
            var instance = ""
            var name = ""
            var first = ""
            val path = ArrayDeque<String>()
            while (true) {
                when (parser.next()) {
                    XmlPullParser.START_TAG -> path.addLast(parser.name.substringAfter(':'))

                    XmlPullParser.END_TAG -> path.removeLast()

                    XmlPullParser.TEXT -> {
                        val text = parser.text.trim()
                        if (text.isEmpty() || path.size < 2) continue
                        val field = path.drop(1).joinToString("/")
                        when {
                            field == "meta/instanceID" -> instance = text
                            field == "meta/instanceName" -> name = text
                            first.isEmpty() && field in texts -> first = text
                        }
                    }

                    XmlPullParser.END_DOCUMENT -> return RecordFacts(instance, name, first)
                }
            }
        }
    }
}

/** The questions whose answers may stand for a record in lists: words, and nothing that is hidden on the screen. */
internal fun textsOf(definition: FormDefinition): Set<String> = definition.questions
    .filter { it.type == QuestionType.TEXT && !it.appearance.masked && !it.appearance.hidden }
    .mapTo(HashSet()) { it.field }

/** What to call a record in lists: by the form's own name for it, by its first answer, or by the day. */
internal fun Context.titleOf(facts: RecordFacts): String {
    val first = facts.firstAnswer
    return when {
        // Before its questions are answered, only what stands between the answers is left: " · ".
        facts.name.any(Char::isLetterOrDigit) -> facts.name

        first.length > LONGEST -> first.take(LONGEST - 1) + "…"

        first.isNotEmpty() -> first

        else -> words(R.string.collect_untitled, "when" to formats.date(System.currentTimeMillis()))
    }
}
