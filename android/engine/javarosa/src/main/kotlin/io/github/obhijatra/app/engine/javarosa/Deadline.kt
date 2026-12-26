// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.util.concurrent.TimeUnit
import java.util.function.Supplier
import org.javarosa.core.model.CompareToNodeExpression
import org.javarosa.core.model.condition.EvaluationContext
import org.javarosa.core.model.condition.FilterStrategy
import org.javarosa.core.model.instance.DataInstance
import org.javarosa.core.model.instance.TreeReference
import org.javarosa.xpath.expr.XPathBoolExpr
import org.javarosa.xpath.expr.XPathExpression

/** A rule of the form took longer than the app allows. */
internal class RuleTooSlow : RuntimeException("a rule took too long")

/** The form engine wraps what goes wrong in a rule in errors of its own. */
internal val Throwable.isTooSlow: Boolean
    get() = generateSequence(this) { it.cause }.take(MOST_CAUSES).any { it is RuleTooSlow }

private const val MOST_CAUSES = 20

/**
 * Ends rules that take too long. Nothing can stop a running computation from outside, so whatever can go on for
 * long asks here from time to time: every rule when it starts, every function of this module, every filter of a
 * long list and every pattern.
 */
internal class Deadline(private val now: () -> Long = System::nanoTime) {
    private var stepEnds = 0L
    private var ruleEnds = 0L

    /** At the start of whatever a screen asks for. Opening and finishing go through the whole form. */
    fun startStep(isWholeForm: Boolean) {
        stepEnds = now() + if (isWholeForm) WHOLE_FORM else ONE_RULE
        ruleEnds = stepEnds
    }

    fun startRule() {
        check()
        ruleEnds = now() + ONE_RULE
    }

    fun check() {
        val time = now()
        if (time - ruleEnds > 0 || time - stepEnds > 0) throw RuleTooSlow()
    }

    private companion object {
        val ONE_RULE: Long = TimeUnit.SECONDS.toNanos(5)
        val WHOLE_FORM: Long = TimeUnit.SECONDS.toNanos(60)
    }
}

/**
 * Filters long lists itself, looking at the clock while it does. Rules that compare one column are left to the form
 * engine, which has an index for them and is quick.
 */
internal class WatchedFilter(private val deadline: Deadline) : FilterStrategy {
    override fun filter(
        sourceInstance: DataInstance<*>,
        nodeSet: TreeReference,
        predicate: XPathExpression,
        children: List<TreeReference>,
        evaluationContext: EvaluationContext,
        next: Supplier<List<TreeReference>>
    ): List<TreeReference> {
        deadline.check()
        if (children.size < LONG || isIndexed(predicate)) return next.get()
        return children.filterIndexed { i, row ->
            if (i % OFTEN == 0) deadline.check()
            predicate.eval(sourceInstance, evaluationContext.rescope(row, i)) == true
        }
    }

    private fun isIndexed(predicate: XPathExpression): Boolean = isComparison(predicate) ||
        (predicate is XPathBoolExpr && isComparison(predicate.a) && isComparison(predicate.b))

    private fun isComparison(predicate: XPathExpression): Boolean = CompareToNodeExpression.parse(predicate) != null

    private companion object {
        const val LONG = 200
        const val OFTEN = 64
    }
}
