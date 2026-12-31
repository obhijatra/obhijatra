// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

/** Finds the fields whose rules depend on each other. The engine only says that there are some. */
internal object Cycles {
    fun fieldsIn(form: ParsedForm): List<String> {
        val needs = HashMap<String, MutableSet<String>>()
        for (bound in form.rules) {
            val needed = bound.rule.getTriggers(Places.refOf(bound.ref)).map(Places::generic)
            for (field in fieldsUnder(bound, form)) needs.getOrPut(field) { HashSet() }.addAll(needed)
        }
        // Whatever needs nothing that is left, or is needed by nothing that is left, is not in a circle.
        while (true) {
            val needed = needs.values.flatten().toSet()
            val free = needs.keys.filter { field -> field !in needed || needs.getValue(field).none { it in needs } }
            if (free.isEmpty()) break
            needs.keys.removeAll(free.toSet())
        }
        val order = form.fields.keys.withIndex().associate { (i, ref) -> ref to i }
        return needs.keys.sortedBy { order[it] ?: -1 }.map(Places::field)
    }

    /** A group that applies or not decides for everything in it. */
    private fun fieldsUnder(bound: BoundRule, form: ParsedForm): List<String> {
        if (bound.rule.kind != RuleKind.RELEVANT) return listOf(bound.ref)
        return form.fields.keys.filter { it.startsWith("${bound.ref}/") } + bound.ref
    }
}
