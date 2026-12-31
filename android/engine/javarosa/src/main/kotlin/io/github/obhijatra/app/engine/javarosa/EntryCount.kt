// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

/**
 * What the number of entries of a repeat follows. A field for numbers and a rule can only mean a number: anything else
 * asks for no entries, in a new record as in one that is corrected. Those that go are set aside and come back with
 * the number. A field for texts, [canHoldWords], can say "two" for a moment or for good, which leaves the entries as
 * they are. In fields it is so in the browser app as well.
 */
internal class EntryCount(val rule: GuardedRule, private val canHoldWords: Boolean) {
    /** How many entries [value] asks for, what the rule gives; null when they stay as they are. */
    fun asked(value: Any): Int? {
        val text = value.toString().trim()
        val number = if (text.isEmpty()) 0.0 else Values.numberIn(text)
        return when {
            canHoldWords -> number?.toInt()
            number == null || number.isInfinite() -> 0
            else -> number.toInt()
        }
    }
}
