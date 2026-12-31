// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/** From here on, letters are so large that what stands beside a text goes under it. */
@Composable
internal fun largeText(): Boolean = LocalDensity.current.fontScale >= 1.5f

/** The heading of a part of a screen, with at most one quiet button beside it. */
@Composable
fun DsHeading(text: String, modifier: Modifier = Modifier, action: String? = null, onAction: () -> Unit = {}) {
    Row(
        modifier.fillMaxWidth().heightIn(min = if (action == null) 0.dp else DsTokens.sizeTargetMin),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(text, Modifier.weight(1f).semantics { heading() }, style = DsType.titleS)
        // Its words end where the text and the rows below end.
        if (action != null) DsButton(action, onAction, Modifier.offset(x = SIDE), ButtonKind.QUIET)
    }
}

/** A line between two rows. It goes from the edge of the text to the other edge of the page. */
@Composable
fun DsDivider(modifier: Modifier = Modifier) {
    HorizontalDivider(modifier, thickness = 1.dp, color = Ds.colours.hairline)
}

/**
 * One line of a list. With [onClick] the whole row can be pressed, and an arrow says that it leads somewhere
 * unless [end] says something else.
 *
 * @param margin the row's own space at both sides, so that the answer to a finger reaches the edges of the screen.
 */
@Composable
fun DsRow(
    title: String,
    modifier: Modifier = Modifier,
    supporting: String? = null,
    icon: DsIcon? = null,
    onClick: (() -> Unit)? = null,
    enabled: Boolean = true,
    margin: Dp = DsTokens.spacePage,
    end: (@Composable () -> Unit)? = null
) {
    val colours = Ds.colours
    val under = largeText()
    Row(
        modifier
            .fillMaxWidth()
            .then(
                if (onClick == null) {
                    Modifier.semantics(mergeDescendants = true) {}
                } else {
                    Modifier.focusRing(DsShapes.s, inside = true).pressable(Role.Button, enabled, onClick)
                }
            )
            .heightIn(min = if (supporting == null) DsTokens.sizeRow1 else DsTokens.sizeRow2)
            .padding(horizontal = margin, vertical = DsTokens.space12)
            .alpha(if (enabled) 1f else 0.5f),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space16),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (icon != null) DsIcon(icon, size = besideText(DsTokens.sizeIcon), colour = colours.muted)
        Column(Modifier.weight(1f)) {
            Text(title, color = colours.onSurface, style = DsType.bodyL.copy(fontWeight = colours.rowWeight))
            if (supporting != null) Text(supporting, color = colours.muted, style = DsType.caption)
            if (end != null && under) Box(Modifier.padding(top = DsTokens.space8)) { end() }
        }
        if (end != null && !under) end()
        if (end == null && onClick != null) DsIcon(DsIcons.ChevronRight, size = besideText(), colour = colours.muted)
    }
}

/** How a question can be answered: one of the options, or any number of them. */
enum class OptionKind { ONE, ANY }

/**
 * An option that can be chosen by pressing anywhere on it. Put options of the kind ONE in a column with
 * `Modifier.selectableGroup()`, so that screen readers can say "2 of 5".
 *
 * @param text a String, or an AnnotatedString for words in another language, see [spokenIn].
 */
@Composable
fun DsOption(
    text: CharSequence,
    chosen: Boolean,
    onChoose: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    kind: OptionKind = OptionKind.ONE,
    supporting: String? = null,
    enabled: Boolean = true,
    picture: (@Composable () -> Unit)? = null
) {
    val colours = Ds.colours
    val edge = when {
        chosen -> colours.primary
        enabled -> colours.outline
        else -> colours.hairline
    }
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = DsTokens.sizeRow1)
            .focusRing(DsShapes.m)
            .clip(DsShapes.m)
            .background(if (chosen) colours.selected else colours.surface)
            .border(if (chosen) colours.border + 1.dp else colours.border, edge, DsShapes.m)
            .then(
                if (kind == OptionKind.ONE) {
                    Modifier.selectable(
                        chosen,
                        enabled = enabled,
                        role = Role.RadioButton,
                        onClick = { onChoose(true) }
                    )
                } else {
                    Modifier.toggleable(chosen, enabled = enabled, role = Role.Checkbox, onValueChange = onChoose)
                }
            )
            .padding(horizontal = DsTokens.space16, vertical = DsTokens.space12)
            .alpha(if (enabled) 1f else 0.5f),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space16),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (kind == OptionKind.ONE) RadioDot(chosen) else TickBox(chosen)
        Column(Modifier.weight(1f)) {
            Text(
                text as? AnnotatedString ?: AnnotatedString("$text"),
                color = colours.onSurface,
                style = DsType.bodyL.copy(fontWeight = colours.rowWeight)
            )
            if (supporting != null) {
                Text(supporting, color = if (chosen) colours.onSelected else colours.muted, style = DsType.caption)
            }
        }
        picture?.invoke()
    }
}

/** A setting that takes effect at once. The whole row can be pressed. */
@Composable
fun DsSwitch(
    text: String,
    on: Boolean,
    onChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    supporting: String? = null,
    enabled: Boolean = true,
    margin: Dp = DsTokens.spacePage
) {
    val colours = Ds.colours
    Row(
        modifier
            .fillMaxWidth()
            .focusRing(DsShapes.s, inside = true)
            .toggleable(on, enabled = enabled, role = Role.Switch, onValueChange = onChange)
            .heightIn(min = DsTokens.sizeRow1)
            .padding(horizontal = margin, vertical = DsTokens.space8)
            .alpha(if (enabled) 1f else 0.5f),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space16),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(Modifier.weight(1f)) {
            Text(text, color = colours.onSurface, style = DsType.bodyL.copy(fontWeight = colours.rowWeight))
            if (supporting != null) Text(supporting, color = colours.muted, style = DsType.caption)
        }
        Switch(
            on,
            onCheckedChange = null,
            thumbContent = if (on) ({ DsIcon(DsIcons.Check, size = 16.dp) }) else null,
            colors = SwitchDefaults.colors(
                checkedThumbColor = colours.onPrimary,
                checkedTrackColor = colours.primary,
                checkedIconColor = colours.primary,
                uncheckedThumbColor = colours.outline,
                uncheckedTrackColor = colours.key,
                uncheckedBorderColor = colours.outline
            )
        )
    }
}

@Composable
private fun RadioDot(chosen: Boolean) {
    val colours = Ds.colours
    Box(
        Modifier.size(besideText(22.dp)).border(2.dp, if (chosen) colours.primary else colours.outline, DsShapes.full),
        contentAlignment = Alignment.Center
    ) {
        if (chosen) Box(Modifier.size(besideText(12.dp)).background(colours.primary, DsShapes.full))
    }
}

@Composable
private fun TickBox(chosen: Boolean) {
    val colours = Ds.colours
    val box = Modifier.size(besideText(22.dp))
    if (chosen) {
        Box(box.background(colours.primary, DsShapes.xs), contentAlignment = Alignment.Center) {
            DsIcon(DsIcons.Check, size = besideText(18.dp), colour = colours.onPrimary)
        }
    } else {
        Box(box.border(2.dp, colours.outline, DsShapes.xs))
    }
}
