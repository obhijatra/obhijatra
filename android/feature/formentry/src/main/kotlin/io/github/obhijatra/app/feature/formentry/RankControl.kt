// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.focusRing
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Choice

/** Putting choices in order: by dragging, with up and down, or by giving a place. */
@Composable
internal fun RankControl(asked: Asked) {
    val choices = asked.question.choices
    val ranked = (asked.answer as? Answer.Several)?.values
    val items = remember(choices, ranked) {
        val byValue = choices.associateBy { it.value }
        ranked.orEmpty().mapNotNull { byValue[it] } + choices.filter { it.value !in ranked.orEmpty() }
    }

    /** Which choice was moved last, and the words for that. */
    var moved by remember { mutableStateOf<Pair<String, String>?>(null) }
    val context = LocalContext.current

    fun move(from: Int, to: Int) {
        if (to !in items.indices || to == from) return
        val order = items.toMutableList().apply { add(to, removeAt(from)) }
        asked.give(Answer.Several(order.map { it.value }))
        val values = arrayOf("label" to nameOf(items[from]), "place" to to + 1, "n" to order.size)
        moved = items[from].value to context.words(R.string.fill_rank_moved, *values)
    }
    FaultLine(asked)
    if (items.isEmpty()) return DsNotice(words(R.string.fill_no_choices))
    Example(words(R.string.fill_rank_how))
    val drag = remember(asked.question.id) { Dragging() }
    Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space8)) {
        items.forEachIndexed { i, choice ->
            key(choice.value) {
                val said = moved?.takeIf { it.first == choice.value }?.second.orEmpty()
                RankRow(choice, i, items.size, ranked != null, said, drag, ::move)
            }
        }
    }
    // An order that is right as it stands has to be given too: nobody can tell it from one not looked at.
    if (ranked == null) {
        DsButton(
            words(R.string.fill_rank_keep),
            { asked.give(Answer.Several(items.map { it.value })) },
            kind = ButtonKind.TONAL,
            icon = DsIcons.Check
        )
    }
}

/** The row under the finger, and where it would go. */
private class Dragging {
    var from by mutableStateOf<Int?>(null)
    var to by mutableIntStateOf(0)
    var shift by mutableFloatStateOf(0f)
    val heights = HashMap<Int, Int>()

    /** Counts the rows whose middle the dragged one has passed. */
    fun drag(by: Float, gap: Float, count: Int) {
        val start = from ?: return
        shift += by
        var left = shift
        var at = start
        while (left > step(at + 1, gap) / 2 && at < count - 1) left -= step(++at, gap)
        while (left < -step(at - 1, gap) / 2 && at > 0) left += step(--at, gap)
        to = at
    }

    private fun step(row: Int, gap: Float): Float = (heights[row] ?: heights[from] ?: 0) + gap

    /** How far row [i] stands from its place while another one is moved. */
    fun offsetOf(i: Int, gap: Float): Float {
        val start = from ?: return 0f
        val space = (heights[start] ?: 0) + gap
        return when (i) {
            start -> shift
            in (start + 1)..to -> -space
            in to..<start -> space
            else -> 0f
        }
    }
}

/** @param said read out when it changes, for the row that has just been moved. */
@Composable
private fun RankRow(
    choice: Choice,
    at: Int,
    count: Int,
    isRanked: Boolean,
    said: String,
    drag: Dragging,
    onMove: (Int, Int) -> Unit
) {
    val colours = Ds.colours
    val name = nameOf(choice)
    val gap = with(LocalDensity.current) { DsTokens.space8.toPx() }
    val up = words(R.string.fill_rank_up, "label" to name)
    val down = words(R.string.fill_rank_down, "label" to name)
    var isPlacing by rememberSaveable { mutableStateOf(false) }
    val move by rememberUpdatedState(onMove)
    val isHeld = drag.from == at
    val inView = remember { BringIntoViewRequester() }
    // It may have been moved off the screen, and what is not there Android does not read out either.
    LaunchedEffect(said) { if (said.isNotEmpty()) inView.bringIntoView() }
    Row(
        Modifier
            .fillMaxWidth()
            .bringIntoViewRequester(inView)
            .zIndex(if (isHeld) 1f else 0f)
            .graphicsLayer { translationY = drag.offsetOf(at, gap) }
            .onSizeChanged { drag.heights[at] = it.height }
            .clip(DsShapes.m)
            .background(if (isHeld) colours.selected else colours.surface)
            .border(colours.border, if (isRanked) colours.primary else colours.outline, DsShapes.m)
            .padding(vertical = DsTokens.space4),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (said.isNotEmpty()) {
            Box(
                Modifier.size(1.dp).semantics {
                    liveRegion = LiveRegionMode.Polite
                    contentDescription = said
                }
            )
        }
        PlaceNumber(at, isRanked, words(R.string.fill_rank_place, "label" to name)) { isPlacing = true }
        Column(
            Modifier.weight(1f).padding(vertical = DsTokens.space8).semantics(mergeDescendants = true) {}
        ) {
            Text(name, style = DsType.bodyL)
            if (choice.isGone) {
                Text(words(R.string.fill_choice_gone), color = colours.muted, style = DsType.caption)
            }
        }
        Column {
            DsIconButton(DsIcons.ArrowUpward, up, { onMove(at, at - 1) }, enabled = at > 0)
            DsIconButton(DsIcons.ArrowDownward, down, { onMove(at, at + 1) }, enabled = at < count - 1)
        }
        DsIcon(
            DsIcons.DragIndicator,
            Modifier
                .padding(DsTokens.space12)
                .pointerInput(choice.value, at, count) {
                    detectDragGestures(
                        onDragStart = {
                            drag.shift = 0f
                            drag.to = at
                            drag.from = at
                        },
                        onDragEnd = {
                            val to = drag.to
                            drag.from = null
                            move(at, to)
                        },
                        onDragCancel = { drag.from = null }
                    ) { change, moved ->
                        change.consume()
                        drag.drag(moved.y, gap, count)
                    }
                },
            colour = colours.muted
        )
    }
    if (isPlacing) {
        DsSheet(words(R.string.fill_rank_place, "label" to name), { isPlacing = false }) {
            val formats = formats()
            ChoiceGrid(List(count) { formats.digits("${it + 1}") }, at, {
                isPlacing = false
                onMove(at, it)
            })
        }
    }
}

/** The place in the order, which also opens the choice of another one. */
@Composable
private fun PlaceNumber(at: Int, isRanked: Boolean, label: String, onOpen: () -> Unit) {
    val number = formats().digits("${at + 1}")
    val place = if (isRanked) number else words(R.string.fill_not_answered)
    Box(
        Modifier
            .defaultMinSize(DsTokens.sizeTargetMin, DsTokens.sizeTargetMin)
            .focusRing(DsShapes.s, inside = true)
            .clip(DsShapes.s)
            .clickable(role = Role.Button, onClick = onOpen)
            .semantics { contentDescription = "$label: $place" },
        contentAlignment = Alignment.Center
    ) {
        Text(
            if (isRanked) number else "–",
            Modifier.clearAndSetSemantics { },
            color = if (isRanked) Ds.colours.primary else Ds.colours.muted,
            style = DsType.titleS
        )
    }
}
