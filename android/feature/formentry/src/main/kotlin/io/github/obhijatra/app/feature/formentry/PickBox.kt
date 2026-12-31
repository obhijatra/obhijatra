// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.focusRing
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/** Looks like a box to fill in, and opens something to choose from. [value] is null while nothing is chosen. */
@Composable
internal fun PickBox(
    label: String,
    value: String?,
    onOpen: () -> Unit,
    modifier: Modifier = Modifier,
    empty: String = words(R.string.fill_choose_one)
) {
    val colours = Ds.colours
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = DsTokens.sizeInputMin)
            .focusRing(DsShapes.m)
            .clip(DsShapes.m)
            .border(colours.border, colours.outline, DsShapes.m)
            .clickable(role = Role.DropdownList, onClick = onOpen)
            .semantics(mergeDescendants = true) { contentDescription = "$label, ${value ?: empty}" }
            .padding(horizontal = DsTokens.space16, vertical = DsTokens.space12),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space12),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            value ?: empty,
            Modifier.weight(1f).clearAndSetSemantics { },
            color = if (value == null) colours.muted else colours.onSurface,
            style = DsType.bodyL
        )
        DsIcon(DsIcons.ExpandMore, colour = colours.muted)
    }
}

/** Numbers or short words in as many columns as there is room for, such as the hours of a day. */
@Composable
internal fun ChoiceGrid(
    items: List<String>,
    chosen: Int?,
    onChoose: (Int) -> Unit,
    modifier: Modifier = Modifier,
    description: (Int) -> String = { items[it] }
) {
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val cell = with(LocalDensity.current) { maxOf(CELL, (DsType.body.fontSize * 2.4f).toDp()) }
        val columns = ((maxWidth + DsTokens.space4) / (cell + DsTokens.space4)).toInt().coerceAtLeast(1)
        Column(Modifier.selectableGroup(), verticalArrangement = Arrangement.spacedBy(DsTokens.space4)) {
            items.indices.chunked(columns).forEach { row ->
                Row(horizontalArrangement = Arrangement.spacedBy(DsTokens.space4)) {
                    row.forEach { Cell(items[it], it == chosen, description(it), Modifier.weight(1f)) { onChoose(it) } }
                    repeat(columns - row.size) { Spacer(Modifier.weight(1f)) }
                }
            }
        }
    }
}

private val CELL = 48.dp

/** One number to press: a day, an hour. */
@Composable
internal fun Cell(
    text: String,
    isChosen: Boolean,
    description: String,
    modifier: Modifier = Modifier,
    isMarked: Boolean = false,
    onChoose: () -> Unit
) {
    val colours = Ds.colours
    val edge = when {
        isChosen -> colours.primary
        isMarked -> colours.outline
        else -> Color.Transparent
    }
    Box(
        modifier
            .heightIn(min = CELL)
            .focusRing(DsShapes.s, inside = true)
            .clip(DsShapes.s)
            .background(if (isChosen) colours.selected else Color.Transparent)
            .border(if (isChosen) colours.border + 1.dp else colours.border, edge, DsShapes.s)
            .selectable(isChosen, role = Role.RadioButton, onClick = onChoose)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center
    ) {
        Text(
            text,
            Modifier.clearAndSetSemantics { },
            color = if (isChosen) colours.onSelected else colours.onSurface,
            style = DsType.body.copy(fontWeight = if (isChosen) DsTokens.weightStrong else colours.rowWeight)
        )
    }
}
