// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusEventModifierNode
import androidx.compose.ui.focus.FocusState
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.drawOutline
import androidx.compose.ui.graphics.drawscope.ContentDrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.node.DrawModifierNode
import androidx.compose.ui.node.ModifierNodeElement
import androidx.compose.ui.node.invalidateDraw
import androidx.compose.ui.platform.InspectorInfo
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/**
 * Puts its children beside each other: equally wide if all of them fit like that, otherwise each as wide as it needs
 * with the rest shared out, and one below the other where the letters are too large for either. For buttons: they
 * never break a word or shrink their text.
 */
@Composable
internal fun SideBySide(modifier: Modifier = Modifier, gap: Dp = DsTokens.space12, content: @Composable () -> Unit) {
    Layout(content, modifier) { measurables, constraints ->
        if (measurables.isEmpty()) return@Layout layout(constraints.minWidth, constraints.minHeight) {}
        val space = gap.roundToPx()
        val wanted = measurables.map { it.maxIntrinsicWidth(Constraints.Infinity) }
        val widest = wanted.max()
        val count = measurables.size
        val width = if (constraints.hasBoundedWidth) constraints.maxWidth else widest * count + space * (count - 1)
        val room = width - space * (count - 1)
        val spare = (room - wanted.sum()) / count
        if (spare >= 0) {
            val widths = if (widest <= room / count) wanted.map { room / count } else wanted.map { it + spare }
            val height = measurables.zip(widths).maxOf { (child, w) -> child.minIntrinsicHeight(w) }
            val placed = measurables.zip(widths) { child, w -> child.measure(Constraints(w, w, height)) }
            layout(width, placed.maxOf { it.height }) {
                var x = 0
                for (child in placed) {
                    child.placeRelative(x, 0)
                    x += child.width + space
                }
            }
        } else {
            val between = DsTokens.spaceTargetGap.roundToPx()
            val placed = measurables.map { it.measure(Constraints(width, width)) }
            layout(width, placed.sumOf { it.height } + between * (count - 1)) {
                var y = 0
                for (child in placed) {
                    child.placeRelative(0, y)
                    y += child.height + between
                }
            }
        }
    }
}

/**
 * The ring round what a keyboard or a switch would press; fingers never see it. It stands a little outside the
 * thing itself, or [inside] where that would be cut off, as in rows from edge to edge.
 */
@Composable
internal fun Modifier.focusRing(shape: Shape, inside: Boolean = false): Modifier =
    this then FocusRingElement(shape, inside, Ds.colours.focus)

private data class FocusRingElement(val shape: Shape, val inside: Boolean, val colour: Color) :
    ModifierNodeElement<FocusRingNode>() {
    override fun create() = FocusRingNode(shape, inside, colour)

    override fun update(node: FocusRingNode) {
        node.shape = shape
        node.inside = inside
        node.colour = colour
        node.invalidateDraw()
    }

    override fun InspectorInfo.inspectableProperties() {
        name = "focusRing"
    }
}

private class FocusRingNode(var shape: Shape, var inside: Boolean, var colour: Color) :
    Modifier.Node(),
    FocusEventModifierNode,
    DrawModifierNode {
    private var focused = false

    override fun onFocusEvent(focusState: FocusState) {
        if (focused == focusState.isFocused) return
        focused = focusState.isFocused
        invalidateDraw()
    }

    override fun ContentDrawScope.draw() {
        drawContent()
        if (!focused) return
        val line = DsTokens.sizeFocusRing.toPx()
        val away = if (inside) -line / 2 - 1.dp.toPx() else DsTokens.sizeFocusOffset.toPx() + line / 2
        val outline = shape.createOutline(Size(size.width + 2 * away, size.height + 2 * away), layoutDirection, this)
        translate(-away, -away) { drawOutline(outline, colour, style = Stroke(line)) }
    }
}
