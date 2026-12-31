// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.PlainTooltip
import androidx.compose.material3.Text
import androidx.compose.material3.TooltipAnchorPosition
import androidx.compose.material3.TooltipBox
import androidx.compose.material3.TooltipDefaults
import androidx.compose.material3.rememberTooltipState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

enum class ButtonKind {
    /** One on a screen: the thing most people came to do. */
    FILLED,

    /** A second way to go on that is nearly as likely. */
    TONAL,
    OUTLINED,

    /** Only words, for what few people need. */
    QUIET,

    /** Deletes something for good. */
    DANGER,

    /** Leads to deleting something. */
    QUIET_DANGER
}

/**
 * A button says what it does: "Delete draft", not "OK".
 *
 * @param busy something is running because of it: it keeps its place but does nothing.
 * @param wide fills the width it is given.
 */
@Composable
fun DsButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    kind: ButtonKind = ButtonKind.OUTLINED,
    icon: DsIcon? = null,
    trailing: DsIcon? = null,
    enabled: Boolean = true,
    busy: Boolean = false,
    wide: Boolean = false
) {
    val colours = Ds.colours
    val (ground, ink) = when (kind) {
        ButtonKind.FILLED -> colours.primary to colours.onPrimary
        ButtonKind.TONAL -> colours.tonal to colours.onTonal
        ButtonKind.DANGER -> colours.error to colours.onError
        ButtonKind.OUTLINED, ButtonKind.QUIET -> null to colours.primary
        ButtonKind.QUIET_DANGER -> null to colours.error
    }
    val edge = when {
        kind == ButtonKind.OUTLINED -> BorderStroke(colours.border, colours.outline)
        kind == ButtonKind.TONAL && colours.highVisibility -> BorderStroke(colours.border, colours.outline)
        else -> null
    }
    val quiet = kind == ButtonKind.QUIET || kind == ButtonKind.QUIET_DANGER
    val working = words(R.string.common_working)
    Button(
        onClick = { if (!busy) onClick() },
        modifier = modifier
            .then(if (wide) Modifier.fillMaxWidth() else Modifier)
            .heightIn(min = DsTokens.sizeTargetMin)
            .focusRing(DsShapes.full)
            .semantics { if (busy) stateDescription = working },
        enabled = enabled,
        shape = DsShapes.full,
        colors = if (ground == null) {
            ButtonDefaults.textButtonColors(contentColor = ink)
        } else {
            ButtonDefaults.buttonColors(containerColor = ground, contentColor = ink)
        },
        elevation = null,
        border = if (enabled) edge else edge?.copy(brush = SolidColor(colours.outline.copy(alpha = 0.38f))),
        contentPadding = PaddingValues(horizontal = if (quiet) SIDE else 20.dp, vertical = DsTokens.space8)
    ) {
        Box(contentAlignment = Alignment.Center) {
            Row(
                Modifier.alpha(if (busy) 0f else 1f),
                horizontalArrangement = Arrangement.spacedBy(DsTokens.space8),
                verticalAlignment = Alignment.CenterVertically
            ) {
                if (icon != null) DsIcon(icon, size = besideText())
                Text(text, Modifier.weight(1f, fill = false), textAlign = TextAlign.Center, style = DsType.label)
                if (trailing != null) DsIcon(trailing, size = besideText())
            }
            if (busy) DsSpinner(size = besideText())
        }
    }
}

/**
 * Words to press, underlined and in the colour of the text around them, for grounds on which the colours of a
 * [DsButton] do not stand out. The line of words stands [SIDE] inside its edges.
 */
@Composable
internal fun WordButton(text: String, onClick: () -> Unit, colour: Color, modifier: Modifier = Modifier) {
    Box(
        modifier
            .defaultMinSize(DsTokens.sizeTargetMin, DsTokens.sizeTargetMin)
            .focusRing(DsShapes.s, inside = true)
            .clip(DsShapes.s)
            .pressable(Role.Button, onClick = onClick)
            .padding(horizontal = SIDE, vertical = DsTokens.space8),
        contentAlignment = Alignment.CenterStart
    ) {
        Text(text, color = colour, style = DsType.label.copy(textDecoration = TextDecoration.Underline))
    }
}

/** The room beside the words of a button without a ground. To line the words up with others, shift it by this. */
internal val SIDE = DsTokens.space12

/**
 * A button that is only a sign. The [label] says what it does, to screen readers and to whoever holds a finger on
 * it.
 *
 * @param chosen for a button that stays on or off; null for one that does something once.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DsIconButton(
    icon: DsIcon,
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    chosen: Boolean? = null
) {
    TooltipBox(
        positionProvider = TooltipDefaults.rememberTooltipPositionProvider(TooltipAnchorPosition.Below),
        tooltip = { PlainTooltip { Text(label, style = DsType.caption) } },
        state = rememberTooltipState(),
        modifier = modifier
    ) {
        val press = if (chosen == null) {
            Modifier.pressable(role = Role.Button, enabled = enabled, onClick = onClick)
        } else {
            Modifier.toggleable(chosen, enabled = enabled, role = Role.Switch, onValueChange = { onClick() })
        }
        val on = chosen == true
        Box(
            Modifier
                .size(DsTokens.sizeTargetMin)
                .focusRing(DsShapes.full)
                .clip(DsShapes.full)
                .then(if (on) Modifier.ground(Ds.colours.selected) else Modifier)
                .then(press)
                .semantics { contentDescription = label },
            contentAlignment = Alignment.Center
        ) {
            val ink = if (on) Ds.colours.onSelected else LocalContentColor.current
            DsIcon(icon, filled = on, colour = if (enabled) ink else ink.copy(alpha = 0.38f))
        }
    }
}
