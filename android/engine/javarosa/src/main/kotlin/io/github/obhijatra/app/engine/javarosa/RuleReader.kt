// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import java.util.TreeSet
import org.javarosa.core.model.Constants
import org.javarosa.core.model.instance.TreeReference
import org.javarosa.xpath.XPathConditional
import org.javarosa.xpath.XPathParseTool
import org.javarosa.xpath.expr.XPathExpression
import org.javarosa.xpath.parser.XPathSyntaxException

/** Reads every rule of a form, puts it in words the engine knows and refuses what could not work. */
internal class RuleReader(private val facts: FormFacts, private val watch: RuleWatch, private val lists: ListSources) {
    private val missing = TreeSet<String>()

    /** @throws FormException when the rule cannot be read */
    fun read(text: String, ref: String, kind: RuleKind, type: String = ""): GuardedRule {
        val fillsDate = kind == RuleKind.CALCULATE && type == "date"
        val written = rewritten(text, ref, kind != RuleKind.CALCULATE && kind != RuleKind.SHOWN, fillsDate)
        // As ODK Collect writes it; the engine would write `true` and `false`.
        val saysYesOrNo = kind == RuleKind.CALCULATE && XPath.readOrNull(written)?.let(RuleWriter::isYesOrNo) == true
        val words = if (saysYesOrNo) "if($written, 1, 0)" else written
        val within = around(ref)
        val seesOthers = within.isNotEmpty() && XPath.readOrNull(written)?.let { seesOthers(it, ref, within) } == true
        val givesRecordId = kind == RuleKind.CALCULATE && RECORD_ID.matches(ref)
        val rule = expression(words, text, ref)
        return GuardedRule(rule, kind, words, watch, dataType(type), within, seesOthers, givesRecordId)
    }

    /** The innermost repeat that the field is in, or is. */
    fun around(ref: String): String =
        facts.repeats.filter { "$ref/".startsWith("$it/") }.maxByOrNull(String::length).orEmpty()

    /** The same for the filter of a list. */
    fun seesOthers(list: Expression, ref: String): Boolean =
        around(ref).let { it.isNotEmpty() && seesOthers(list, ref, it) }

    /** Whether a rule looks at entries of the repeats around it other than the one it stands in. */
    private fun seesOthers(rule: Expression, ref: String, within: String): Boolean {
        var found = false
        XPath.visit(rule) { part ->
            if (part is Expression.Call && part.name == "indexed-repeat") found = true
            val isFromHere = ((part as? Expression.Path)?.head as? Expression.Call)?.name == "current"
            if (part !is Expression.Path || (part.head != null && !isFromHere)) return@visit
            val isRelative = isFromHere || part.steps.firstOrNull() != Step.Word("/")
            var at = if (isRelative) ref else ""
            for (step in part.steps) {
                if (step == Step.Word("/")) continue
                val goesDown = step is Step.Word && step.text != ".." && step.text != "."
                if (step is Step.Word) at = XPath.resolve(at, step.text)
                val isRepeatAround = at in facts.repeats && "$within/".startsWith("$at/")
                if (isRepeatAround && (step is Step.Predicate || (isRelative && goesDown))) found = true
            }
        }
        return found
    }

    /** For what is not a rule of its own, such as the source of a list of choices. */
    fun readPlain(text: String, ref: String): XPathExpression =
        expression(rewritten(text, ref, decides = false, fillsDate = false), text, ref)

    /** After the last rule: refuses the form with the names of all functions that this app does not have. */
    fun mustKnowAll() {
        if (missing.isEmpty()) return
        val names = mapOf("functions" to missing.joinToString(", "))
        throw FormException(FormErrorCode.FORM_FUNCTION_MISSING, names)
    }

    private fun rewritten(text: String, ref: String, decides: Boolean, fillsDate: Boolean): String {
        if (text.length > MOST_CHARACTERS) {
            val reason = "the rule for \"${Places.field(ref)}\" is longer than $MOST_CHARACTERS characters"
            throw FormException(FormErrorCode.FORM_UNUSABLE, mapOf("reason" to reason))
        }
        // The engine says best what is wrong with a rule that cannot be read.
        val rule = XPath.readOrNull(text)?.let(XPath::withoutPrefixes) ?: return text
        XPath.visit(rule) {
            if (it is Expression.Call) look(it, ref)
            if (it is Expression.Path && XPath.takesAll(it)) throw unreadable(text)
        }
        return XPath.write(RuleWriter(facts, ref).rewrite(rule, decides, fillsDate, missing))
    }

    private fun look(call: Expression.Call, ref: String) {
        val first = XPath.literal(call.args.firstOrNull())
        when (call.name) {
            "instance" -> first?.let(lists::mustHave)

            "pulldata" -> first?.let { lists.table(csvName(it)) }

            "regex" -> XPath.literal(call.args.getOrNull(1))?.let { pattern ->
                val problem = Patterns.problem(pattern) ?: return
                val details =
                    mapOf("field" to Places.field(ref), "pattern" to pattern, "reason" to problem.message.orEmpty())
                val code = if (problem.isUnsafe) FormErrorCode.FORM_PATTERN_UNSAFE else FormErrorCode.FORM_PATTERN
                throw FormException(code, details)
            }
        }
    }

    private fun expression(words: String, original: String, ref: String): XPathExpression = try {
        // Some of what the engine cannot do shows only when it looks for the fields in a rule.
        XPathParseTool.parseXPath(words).also {
            XPathConditional(it).getTriggers(if (ref.isEmpty()) TreeReference.rootRef() else Places.refOf(ref))
        }
    } catch (e: XPathSyntaxException) {
        throw unreadable(original, e)
    } catch (e: RuntimeException) {
        // An XPathException, or any other when the engine trips over what somebody has written.
        throw unreadable(original, e)
    }

    private fun unreadable(original: String, cause: Exception? = null) =
        FormException(FormErrorCode.FORM_EXPRESSION, mapOf("expression" to original.trim()), cause)

    companion object {
        private val RECORD_ID = Regex("/[^/]+/meta/instanceID")

        /** The longest rule seen in a real form has a few thousand. */
        private const val MOST_CHARACTERS = 50_000

        fun dataType(type: String): Int = when (type) {
            "int" -> Constants.DATATYPE_INTEGER
            "decimal" -> Constants.DATATYPE_DECIMAL
            "date" -> Constants.DATATYPE_DATE
            "time" -> Constants.DATATYPE_TIME
            "dateTime" -> Constants.DATATYPE_DATE_TIME
            else -> Constants.DATATYPE_TEXT
        }
    }
}
