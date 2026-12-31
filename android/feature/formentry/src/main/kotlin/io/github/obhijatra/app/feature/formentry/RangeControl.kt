// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitHorizontalTouchSlopOrCancellation
import androidx.compose.foundation.gestures.horizontalDrag
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsOption
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.focusRing
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.Formats
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.RangeSettings
import io.github.obhijatra.app.engine.api.RangeStyle
import java.math.BigDecimal
import java.math.RoundingMode
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.roundToInt
import kotlin.math.sign

/** The steps of a scale, which may run downwards and have decimals. */
internal class Scale(settings: RangeSettings?) {
    private val range = settings ?: RangeSettings(0.0, 10.0, 1.0, null, null, emptyList())
    private val step = abs(range.step).takeIf { it > 0 } ?: 1.0
    private val isUp = range.end >= range.start

    val steps = max(1, (abs(range.end - range.start) / step + SLACK).toInt())

    /** The digits behind the point, so that 0.1 taken three times is 0.3. */
    private val decimals = listOf(range.start, range.step).maxOf { plainNumber(it).substringAfter('.', "").length }

    fun valueAt(i: Int): Double = BigDecimal.valueOf(range.start + (if (isUp) step else -step) * i)
        .setScale(decimals, RoundingMode.HALF_UP).toDouble()

    fun placeOf(value: Double): Int = (abs(value - range.start) / step).roundToInt().coerceIn(0, steps)

    /** Where an untouched slider would stand: at the form's suggestion, or in the middle. */
    val rest: Int = range.placeholder?.let(::placeOf) ?: (steps / 2)

    private val names = range.ticks.associate { placeOf(it.value) to it.label.said() }

    fun nameOf(i: Int): String? = names[i]

    /** "3", or "3 · Now and then" where the form names the step. */
    fun said(i: Int, formats: Formats): String =
        listOfNotNull(formats.number(valueAt(i), isGrouped = false), names[i]).joinToString(" · ")

    /** The marks under the line, unless there are too many to tell apart. */
    val ticks: List<Int> = run {
        val every = range.tickInterval?.let { max(1, (it / step).roundToInt()) } ?: 1
        if (steps / every > MOST_TICKS) emptyList() else (0..steps step every).toList()
    }

    private companion object {
        const val SLACK = 1e-6
        const val MOST_TICKS = 30
    }
}

/** A number on a scale: a slider, stars or a list. */
@Composable
internal fun RangeControl(asked: Asked) {
    val scale = remember(asked.question.settings.range) { Scale(asked.question.settings.range) }
    val at = (asked.answer as? Answer.Number)?.let { scale.placeOf(it.value) }
    val give = { i: Int -> asked.give(Answer.Number(scale.valueAt(i))) }
    val formats = formats()
    FaultLine(asked)
    when (asked.question.appearance.range) {
        RangeStyle.RATING -> Stars(scale, at, give)

        RangeStyle.PICKER -> {
            val items = remember(scale, formats) { List(scale.steps + 1) { scale.said(it, formats) } }
            var isOpen by rememberSaveable { mutableStateOf(false) }
            PickBox(asked.label, at?.let(items::get), { isOpen = true })
            if (isOpen) {
                DsSheet(asked.label, { isOpen = false }) {
                    val isShort = items.all { it.length <= SHORT }
                    val choose = { i: Int ->
                        isOpen = false
                        give(i)
                    }
                    if (isShort) ChoiceGrid(items, at, choose) else ChoiceList(items, at, choose)
                }
            }
        }

        else -> {
            Text(
                at?.let { scale.said(it, formats) } ?: words(R.string.fill_slider_empty),
                Modifier.clearAndSetSemantics { },
                color = if (at == null) Ds.colours.muted else Ds.colours.onSurface,
                style = if (at == null) DsType.body else DsType.title
            )
            ScaleSlider(scale, at, asked.label, !asked.question.appearance.noTicks, give)
        }
    }
}

private const val SHORT = 4

@Composable
private fun ChoiceList(items: List<String>, chosen: Int?, onChoose: (Int) -> Unit) = Column(
    Modifier.selectableGroup(),
    verticalArrangement = Arrangement.spacedBy(DsTokens.space8)
) { items.forEachIndexed { i, item -> DsOption(item, i == chosen, { onChoose(i) }) } }

/** One star for each step after the first value, as many as are chosen filled. */
@Composable
private fun Stars(scale: Scale, at: Int?, onChoose: (Int) -> Unit) {
    val formats = formats()
    val count = scale.steps + 1
    FlowRow(Modifier.selectableGroup()) {
        repeat(count) { i ->
            val label = words(R.string.fill_stars, "n" to scale.valueAt(i), "of" to scale.valueAt(scale.steps))
            Box(
                Modifier
                    .size(DsTokens.sizeTargetMin)
                    .focusRing(DsShapes.full)
                    .clip(DsShapes.full)
                    .selectable(i == at, role = Role.RadioButton) { onChoose(i) }
                    .semantics { contentDescription = scale.nameOf(i) ?: label },
                contentAlignment = Alignment.Center
            ) {
                val isFull = at != null && i <= at
                DsIcon(
                    if (isFull) DsIcons.StarRate else DsIcons.Star,
                    size = 36.dp,
                    colour = if (isFull) Ds.colours.primary else Ds.colours.outline
                )
            }
        }
    }
    at?.let { Text(scale.said(it, formats), color = Ds.colours.muted, style = DsType.caption) }
}

/**
 * A line with a thumb, which is not there until someone has touched it, so that nobody takes where it would stand
 * for an answer. The engine hears of it when the finger is up. On a keyboard the arrows to both sides move the thumb;
 * up and down lead on to what stands above and below.
 */
@Composable
private fun ScaleSlider(scale: Scale, at: Int?, label: String, hasTicks: Boolean, onGive: (Int) -> Unit) {
    val formats = formats()
    val colours = Ds.colours
    var held by remember { mutableStateOf<Int?>(null) }
    val shown = held ?: at
    val give by rememberUpdatedState(onGive)
    val said = shown?.let { scale.said(it, formats) } ?: words(R.string.fill_slider_empty)
    val letGo = {
        held?.let { give(it) }
        held = null
    }
    val isTouched = LocalInputModeManager.current.inputMode == InputMode.Touch
    Canvas(
        Modifier
            .fillMaxWidth()
            .height(DsTokens.sizeInputMin)
            .focusRing(DsShapes.s)
            .onKeyEvent {
                // Not what was last drawn: a key that is held is quicker.
                val stands = held ?: at ?: scale.rest
                val to = when (it.key) {
                    Key.DirectionLeft -> stands - 1
                    Key.DirectionRight -> stands + 1
                    Key.MoveHome -> 0
                    Key.MoveEnd -> scale.steps
                    else -> return@onKeyEvent false
                }
                if (it.type == KeyEventType.KeyDown) held = to.coerceIn(0, scale.steps) else letGo()
                true
            }
            .onFocusChanged { if (!it.isFocused) letGo() }
            // "Next" on the phone's own keyboard leads from one box to type in to the next, and past this.
            .focusProperties { canFocus = !isTouched }
            .focusable()
            .semantics {
                contentDescription = label
                stateDescription = said
                val now = shown ?: scale.rest
                progressBarRangeInfo =
                    ProgressBarRangeInfo(now.toFloat(), 0f..scale.steps.toFloat(), max(0, scale.steps - 1))
                setProgress {
                    // Between only two places a screen reader goes a twentieth of the way, which is meant as a step.
                    val to = if (scale.steps == 1) now + sign(it - now).toInt() else it.roundToInt()
                    give(to.coerceIn(0, scale.steps))
                    true
                }
            }
            .pointerInput(scale) {
                val margin = THUMB.toPx()

                fun placeAt(x: Float) =
                    ((x - margin) / (size.width - 2 * margin) * scale.steps).roundToInt().coerceIn(0, scale.steps)
                awaitEachGesture {
                    val down = awaitFirstDown()
                    // A finger that goes up or down scrolls the page; one that goes along the line moves the thumb.
                    val along = awaitHorizontalTouchSlopOrCancellation(down.id) { change, _ -> change.consume() }
                    if (along == null) {
                        val isTap = currentEvent.changes.all { !it.pressed && !it.isConsumed }
                        if (isTap) give(placeAt(down.position.x))
                        return@awaitEachGesture
                    }
                    held = placeAt(along.position.x)
                    horizontalDrag(along.id) {
                        held = placeAt(it.position.x)
                        it.consume()
                    }
                    letGo()
                }
            }
    ) {
        val margin = THUMB.toPx()
        val line = size.width - 2 * margin
        val middle = size.height / 2

        fun x(i: Int) = margin + line * i / scale.steps
        drawLine(colours.key, Offset(margin, middle), Offset(size.width - margin, middle), 8.dp.toPx(), StrokeCap.Round)
        if (hasTicks) scale.ticks.forEach { drawCircle(colours.outline, 2.dp.toPx(), Offset(x(it), middle)) }
        if (shown != null) {
            drawLine(colours.primary, Offset(margin, middle), Offset(x(shown), middle), 8.dp.toPx(), StrokeCap.Round)
            drawCircle(colours.primary, THUMB.toPx(), Offset(x(shown), middle))
        }
    }
    Marks(scale)
}

private val THUMB = 14.dp

/** What the two ends of the line mean. */
@Composable
private fun Marks(scale: Scale) {
    val formats = formats()
    Row(Modifier.fillMaxWidth().clearAndSetSemantics { }, Arrangement.spacedBy(DsTokens.space16)) {
        Text(scale.said(0, formats), Modifier.weight(1f), color = Ds.colours.muted, style = DsType.caption)
        Text(
            scale.said(scale.steps, formats),
            Modifier.weight(1f),
            color = Ds.colours.muted,
            style = DsType.caption,
            textAlign = TextAlign.End
        )
    }
}
