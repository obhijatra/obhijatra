// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.CalculationError
import java.util.Date
import org.javarosa.core.model.Constants
import org.javarosa.core.model.condition.EvaluationContext
import org.javarosa.core.model.instance.DataInstance
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference
import org.javarosa.core.model.utils.DateUtils
import org.javarosa.xpath.XPathConditional
import org.javarosa.xpath.expr.XPathExpression
import org.javarosa.xpath.expr.XPathFuncExpr

/** What a rule decides, and what counts when it cannot be worked out. */
internal enum class RuleKind(val fallback: Any) {
    CALCULATE(""),
    RELEVANT(true),
    REQUIRED(false),
    READONLY(false),
    CONSTRAINT(true),

    /** A value shown within a text. */
    SHOWN("")
}

/** What went wrong in the rules of one record, by the place of the field. */
internal class RuleErrors {
    private class Found(val at: TreeReference, val reason: String)

    private val found = LinkedHashMap<String, Found>()

    fun put(place: String, at: TreeReference, error: RuntimeException) {
        found[place] = Found(at, error.message ?: error.javaClass.simpleName)
    }

    fun clear(place: () -> String) {
        if (found.isNotEmpty()) found.remove(place())
    }

    /**
     * Those in the record as it is now. An entry that was taken out took its mistakes with it, and what does not apply
     * is not part of the record: the engine works it out all the same, from answers that are not there.
     */
    fun of(model: FormModel): List<CalculationError> = found.values
        .filter { model.nodeAt(it.at)?.isRelevant == true }
        .map { CalculationError(model.form.watch.places.path(it.at), it.reason) }
}

/** Some calculations give something else each time. */
internal enum class Keeping {
    NOTHING,

    /** What was drawn by chance stays, as when a draft is opened again. */
    CHANCE,

    /** What the clock said stays too, as when entries come or go. */
    CHANCE_AND_TIME
}

/** What a session puts in the place of the engine while its rules are worked out. */
internal interface RuleHost {
    /** The ID of a record that takes the place of another one; null for any other, whose ID the form may work out. */
    val correctionId: String?

    fun now(): Long

    /** The words of a choice of the question at [question], a path as the form writes it. */
    fun choiceName(value: String, question: String, context: EvaluationContext): String

    /** The words with this ID in the language of the session. */
    fun translated(id: String): String
}

/** The record whose rules are being worked out. There is one at a time, because the engine does one thing at a time. */
internal class RuleWatch(val places: Places) : RuleSurroundings {
    override val deadline = Deadline()
    lateinit var files: ListFiles
    var host: RuleHost? = null
    var errors = RuleErrors()

    /** Which calculations stay as they are while everything is worked out again. */
    var keeping = Keeping.NOTHING

    /** While a record or an entry begins, first answers can come from questions that do not apply: see [Beginning]. */
    var hidesNothing = false

    /** Whether a question would have been hidden meanwhile. */
    var wouldHide = false

    override fun now(): Long = host?.now() ?: System.currentTimeMillis()

    override fun table(fileName: String): ListTable = files.table(fileName)

    override fun choiceName(value: String, question: String, context: EvaluationContext): String =
        host?.choiceName(value, question, context).orEmpty()

    override fun translated(id: String): String = host?.translated(id).orEmpty()
}

/**
 * A rule of the form that cannot do harm: it has a time limit, and when it cannot be worked out, the fault is noted and
 * the form goes on. By itself the engine would stop there, and leave the rules after it undone.
 */
internal class GuardedRule(
    expression: XPathExpression,
    val kind: RuleKind,
    private val words: String,
    private val watch: RuleWatch,
    /** The type of the field that a calculation fills. */
    private val type: Int = Constants.DATATYPE_NULL,
    /** The innermost repeat that the field is in; empty outside repeats. */
    private val within: String = "",
    /** It looks at other entries of the repeat it stands in, such as the one before. */
    val seesOtherEntries: Boolean = false,
    /** It works out the ID of the record. */
    private val givesRecordId: Boolean = false
) : XPathConditional(expression) {
    private val changesBy: Keeping = when {
        kind != RuleKind.CALCULATE -> Keeping.NOTHING
        BY_CHANCE.containsMatchIn(words) -> Keeping.CHANCE
        BY_TIME.containsMatchIn(words) -> Keeping.CHANCE_AND_TIME
        else -> Keeping.NOTHING
    }

    /** Its value is in the language of the session, such as the words of a choice. */
    val givesWords: Boolean = kind == RuleKind.CALCULATE && IN_WORDS.containsMatchIn(words)

    override fun evalRaw(model: DataInstance<*>?, evalContext: EvaluationContext): Any {
        val at: TreeReference = evalContext.contextRef
        // The form can take it from a field that stays as it was, and would give the ID of an earlier record again.
        if (givesRecordId) watch.host?.correctionId?.let { return it }
        if (changesBy != Keeping.NOTHING && changesBy <= watch.keeping) kept(evalContext)?.let { return it }
        return try {
            watch.deadline.startRule()
            val value: Any? = expr.eval(model, evalContext)
            val result = when (kind) {
                RuleKind.CALCULATE -> fitted(XPathFuncExpr.unpack(value))
                RuleKind.SHOWN -> textOf(value, evalContext)
                else -> XPathFuncExpr.toBoolean(value)
            }
            watch.errors.clear { placeOf(at) }
            if (kind == RuleKind.RELEVANT && watch.hidesNothing) applies(result) else result
        } catch (e: RuntimeException) {
            if (e.isTooSlow) throw RuleTooSlow()
            // What goes wrong in a text shows on the screen; it is not in the record.
            if (kind != RuleKind.SHOWN) watch.errors.put(placeOf(at), at, e)
            kind.fallback
        }
    }

    private fun applies(result: Any): Boolean {
        if (result == false) watch.wouldHide = true
        return true
    }

    override fun evalReadable(model: DataInstance<*>?, evalContext: EvaluationContext): String =
        evalRaw(model, evalContext).toString()

    private fun placeOf(at: TreeReference): String = "$kind ${at.toString(true)}"

    private fun kept(context: EvaluationContext): Any? {
        val node = context.resolveReference(context.contextRef) as? TreeElement ?: return null
        val text = Values.written(node).ifEmpty { return null }
        return fitted(if (type == Constants.DATATYPE_TEXT) Values.dateIn(text) ?: text else text)
    }

    /** So that a calculated date or number is the same thing before and after the record was closed. */
    private fun fitted(value: Any?): Any = when {
        value is String && type == Constants.DATATYPE_DATE -> DateUtils.parseDate(value) ?: value
        value is String && isNumber(type) -> Values.numberIn(value) ?: value
        value is Date && isNumber(type) -> XPathFuncExpr.toString(value)
        else -> value ?: ""
    }

    private fun isNumber(type: Int) = type == Constants.DATATYPE_INTEGER || type == Constants.DATATYPE_DECIMAL

    /**
     * The engine works out equal rules once for all their fields. That must not happen to calculations: two fields with
     * `uuid()` would get the same one. Nor may one rule serve fields inside and outside a repeat.
     */
    override fun equals(other: Any?): Boolean = this === other ||
        (
            other is GuardedRule && kind != RuleKind.CALCULATE && kind == other.kind && words == other.words &&
                within == other.within
            )

    override fun hashCode(): Int = 31 * kind.hashCode() + words.hashCode()

    private companion object {
        val BY_CHANCE = Regex("""\b(?:once|uuid|random)\s*\(""")
        val BY_TIME = Regex("""\bsession-(?:now|today)\s*\(""")
        val IN_WORDS = Regex("""\b(?:choice-name|itext)\s*\(""")
    }
}
