// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.net.URLDecoder
import java.net.URLEncoder

/**
 * The answers that every choice of a list had to equal at one moment, as in `village = /data/village`. When such an
 * answer becomes another one, no earlier choice is right any longer. Other filters do not say so for certain: what is
 * "not chosen yet in another entry" changes with the choice itself.
 *
 * There is one set of answers for each condition, because a path can lead to several entries of a repeat.
 */
internal class Narrowing(private val answers: List<List<String>>) {
    /** Whether the choices that were right then cannot be right [now]. */
    fun isRuledOut(now: Narrowing): Boolean = answers.withIndex().any { (i, then) ->
        then.isNotEmpty() && then.none { it in now.answers.getOrElse(i) { emptyList() } }
    }

    val isEmpty: Boolean get() = answers.all(List<String>::isEmpty)

    /** For a draft: `pond,1+2`. */
    fun write(): String = answers.joinToString(",") { given ->
        given.joinToString(" ") { URLEncoder.encode(it, UTF_8) }
    }

    companion object {
        private const val UTF_8 = "UTF-8"

        /** Null when it is not what [write] gives. */
        fun read(text: String): Narrowing? = try {
            Narrowing(
                text.split(',').map { given ->
                    given.split(' ').filter(String::isNotEmpty).map { URLDecoder.decode(it, UTF_8) }
                }
            )
        } catch (_: IllegalArgumentException) {
            null
        }

        /** The answers that narrow down what the question at [ref] offers, by their places in the form. */
        fun placesIn(nodes: Expression.Path, ref: String): List<String> =
            nodes.steps.filterIsInstance<Step.Predicate>().flatMap { conditionsIn(it, ref) }.map { it.second }

        /** What is left of a filter without the conditions that do not say for certain what is right. */
        fun certainOf(filter: Step.Predicate, ref: String): List<Step> =
            conditionsIn(filter, ref).map { Step.Predicate(it.first) }

        /** The conditions of such answers, each with the place of its answer. */
        private fun conditionsIn(filter: Step.Predicate, ref: String): List<Pair<Expression, String>> =
            allOf(filter.rule).mapNotNull { rule ->
                if (rule !is Expression.Binary || rule.operator != "=") return@mapNotNull null
                val (answer, column) =
                    if (isAnswer(rule.left)) rule.left to rule.right else rule.right to rule.left
                if (readsAnswer(column)) null else placeOf(answer, ref)?.let { rule to it }
            }

        /** The conditions that have to hold all together. */
        private fun allOf(rule: Expression): List<Expression> = when {
            rule is Expression.Brackets -> allOf(rule.inside)
            rule is Expression.Binary && rule.operator == "and" -> allOf(rule.left) + allOf(rule.right)
            else -> listOf(rule)
        }

        /** Whether this is an answer in the record, and not a column of the list. */
        private fun isAnswer(e: Expression): Boolean = when (val head = (e as? Expression.Path)?.head) {
            null -> e is Expression.Path && e.steps.firstOrNull() == Step.Word("/")
            else -> head is Expression.Call && head.name == "current"
        }

        private fun readsAnswer(e: Expression): Boolean {
            var reads = false
            XPath.visit(e) { if (isAnswer(it)) reads = true }
            return reads
        }

        /** Null when it is no answer, or when it says by a rule of its own which entry is meant. */
        private fun placeOf(e: Expression, ref: String): String? {
            if (e !is Expression.Path || !isAnswer(e)) return null
            val path = XPath.plainPath(e.copy(head = null)) ?: return null
            return XPath.resolve(ref, if (e.head == null) path else path.removePrefix("/"))
        }
    }
}
