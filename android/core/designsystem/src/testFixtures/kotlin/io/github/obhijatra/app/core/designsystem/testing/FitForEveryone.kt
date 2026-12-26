// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem.testing

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.SemanticsNodeInteractionsProvider
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.toSize
import kotlin.math.roundToInt

/** The smallest side of anything that a finger has to hit, in dp. */
private const val TARGET = 48f

/**
 * Looks at everything on the screen, dialogs and sheets included, and fails with a list of all faults:
 *
 * - a thing to press that is smaller than 48 dp, however large its invisible surroundings are;
 * - a thing to press or to fill in without words for a screen reader;
 * - text that is cut off, shortened with dots, or broken in the middle of a word.
 *
 * Call it with letters at 200 per cent as well; [showIn] does that. What lies outside a part that scrolls is not
 * cut off, but only what a lazy list has drawn is looked at.
 *
 * @param mayBreak texts without places to break, such as addresses and fingerprints.
 */
fun SemanticsNodeInteractionsProvider.assertFitForEveryone(mayBreak: (String) -> Boolean = { false }) {
    val faults = faultsForEveryone(mayBreak)
    if (faults.isNotEmpty()) {
        throw AssertionError(faults.joinToString("\n", "Not everyone can use this screen:\n") { "- $it" })
    }
}

/** What [assertFitForEveryone] would complain about. */
fun SemanticsNodeInteractionsProvider.faultsForEveryone(mayBreak: (String) -> Boolean = { false }): List<String> =
    onAllNodes(isRoot(), useUnmergedTree = true).fetchSemanticsNodes()
        .flatMap { root -> root.andBelow().flatMap { it.faults(mayBreak) } }
        .distinct()

private fun SemanticsNode.faults(mayBreak: (String) -> Boolean): List<String> = buildList {
    val field = SemanticsActions.SetText in config
    if (field || SemanticsActions.OnClick in config) {
        val width = this@faults.size.width / layoutInfo.density.density
        val height = this@faults.size.height / layoutInfo.density.density
        // Half a pixel may be lost where a size is rounded.
        if (width < TARGET - 0.5f || height < TARGET - 0.5f) {
            add("${name()} is ${width.roundToInt()} by ${height.roundToInt()} dp; it needs 48 by 48")
        }
        if (words().isEmpty()) add("${name()} has no words for a screen reader")
    }
    if (field) return@buildList
    val layout = layout() ?: return@buildList
    val text = layout.layoutInput.text.text
    if (text.isBlank()) return@buildList
    if (layout.isTooLarge()) add("the text \"$text\" does not fit")
    if (isCutOff()) add("the text \"$text\" is cut off by what is around it")
    val broken = layout.brokenWord()
    if (broken != null && !mayBreak(text)) add("the text \"$text\" is broken inside the word \"$broken\"")
}

private fun SemanticsNode.andBelow(): List<SemanticsNode> = listOf(this) + children.flatMap { it.andBelow() }

/** What a screen reader says of this node: its own words and those of its parts that it does not reach alone. */
private fun SemanticsNode.words(): List<String> {
    val own = config.getOrNull(SemanticsProperties.ContentDescription).orEmpty() +
        config.getOrNull(SemanticsProperties.Text).orEmpty().map { it.text } +
        listOfNotNull(config.getOrNull(SemanticsProperties.HintText))
    val parts = children.filterNot { it.config.isMergingSemanticsOfDescendants }.flatMap { it.words() }
    return (own + parts).filter { it.isNotBlank() }
}

private fun SemanticsNode.name(): String {
    val kind = config.getOrNull(SemanticsProperties.Role)?.toString()
        ?: if (SemanticsActions.SetText in config) "Field" else "Something to press"
    val at = positionInRoot.let { "${it.x.roundToInt()}, ${it.y.roundToInt()}" }
    return "$kind ${words().firstOrNull()?.let { "\"$it\"" } ?: "at $at"}"
}

private fun SemanticsNode.layout(): TextLayoutResult? {
    val found = mutableListOf<TextLayoutResult>()
    val given = config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(found) == true
    return if (given) found.firstOrNull() else null
}

/** Not `hasVisualOverflow`, which also compares the width that the text was offered. */
private fun TextLayoutResult.isTooLarge(): Boolean = multiParagraph.didExceedMaxLines ||
    multiParagraph.height > size.height + 1 ||
    (0 until lineCount).any { isLineEllipsized(it) || getLineRight(it) - getLineLeft(it) > size.width + 1 }

/** True if a part of it can be seen or reached by nobody. */
private fun SemanticsNode.isCutOff(): Boolean {
    val above = generateSequence(parent) { it.parent }.toList()
    val scrollsDown = above.any { SemanticsProperties.VerticalScrollAxisRange in it.config }
    val scrollsAside = above.any { SemanticsProperties.HorizontalScrollAxisRange in it.config }
    val screen = above.lastOrNull()?.size?.toSize() ?: return false
    val seen = boundsInRoot.intersect(Rect(Offset.Zero, screen))
    val hidden = seen.width <= 0 || seen.height <= 0
    if (hidden && (scrollsDown || scrollsAside)) return false
    return (!scrollsDown && seen.height < size.height - 1) || (!scrollsAside && seen.width < size.width - 1)
}

private fun TextLayoutResult.brokenWord(): String? {
    val text = layoutInput.text.text
    for (line in 0 until lineCount - 1) {
        val end = getLineEnd(line)
        if (end !in 1 until text.length || !text[end - 1].isPartOfWord() || !text[end].isPartOfWord()) continue
        val from = text.substring(0, end).indexOfLast { !it.isPartOfWord() } + 1
        val to = text.indexOfAny(charArrayOf(' ', '\n'), end).takeIf { it > 0 } ?: text.length
        return text.substring(from, to)
    }
    return null
}

/** Letters, digits and the signs that Bangla writes round a letter. */
private fun Char.isPartOfWord(): Boolean = isLetterOrDigit() ||
    category == CharCategory.NON_SPACING_MARK ||
    category == CharCategory.COMBINING_SPACING_MARK ||
    this == '\u200C' ||
    this == '\u200D'
