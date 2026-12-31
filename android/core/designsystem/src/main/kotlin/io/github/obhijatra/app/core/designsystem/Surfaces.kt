// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/**
 * A thing that stands on its own among others like it: a household in a list, a record to correct. A screen about
 * one subject needs headings and space, not cards; and a card never stands inside another.
 *
 * @param quiet on a slightly darker ground instead of inside a line.
 */
@Composable
fun DsCard(
    modifier: Modifier = Modifier,
    quiet: Boolean = false,
    onClick: (() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit
) {
    val colours = Ds.colours
    val edge = if (quiet && !colours.highVisibility) Color.Transparent else colours.hairline
    Column(
        modifier
            .fillMaxWidth()
            .focusRing(DsShapes.l)
            .clip(DsShapes.l)
            .background(if (quiet) colours.raised else colours.surface)
            .border(colours.border, edge, DsShapes.l)
            .then(if (onClick == null) Modifier else Modifier.pressable(Role.Button, onClick = onClick))
            .padding(DsTokens.space16),
        verticalArrangement = Arrangement.spacedBy(DsTokens.space12),
        content = content
    )
}

/**
 * Something the person should know about this screen. Only what needs doing something about gets a coloured
 * ground; the rest has a coloured sign. A change of it is read out when the screen reader has finished speaking.
 */
@Composable
fun DsNotice(
    text: String,
    modifier: Modifier = Modifier,
    tone: Tone = Tone.INFO,
    heading: String? = null,
    icon: DsIcon? = null,
    action: String? = null,
    onAction: () -> Unit = {},
    onDismiss: (() -> Unit)? = null
) {
    val colours = Ds.colours
    val strong = tone == Tone.WARNING || tone == Tone.ERROR
    val (tint, onTint) = tone.tint()
    val ink = if (strong) onTint else colours.onSurface
    Row(
        modifier
            .fillMaxWidth()
            .ground(if (strong) tint else colours.bar, DsShapes.m, if (strong) tone.sign() else colours.outline)
            .semantics { liveRegion = LiveRegionMode.Polite }
            .padding(start = DsTokens.space16, end = if (onDismiss == null) DsTokens.space16 else 0.dp),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space12)
    ) {
        val sign = besideText(DsTokens.sizeIcon)
        val firstLine = with(LocalDensity.current) { DsType.body.lineHeight.toDp() }
        DsIcon(
            icon ?: tone.usualIcon(),
            Modifier.padding(top = DsTokens.space12 + ((firstLine - sign) / 2).coerceAtLeast(0.dp)),
            size = sign,
            colour = if (strong && !colours.highVisibility) onTint else tone.sign()
        )
        Column(
            Modifier
                .weight(1f)
                .padding(top = DsTokens.space12, bottom = if (action == null) DsTokens.space12 else DsTokens.space4)
        ) {
            if (heading != null) {
                Text(
                    heading,
                    Modifier.semantics { heading() },
                    color = ink,
                    style = DsType.label.copy(fontSize = DsType.body.fontSize)
                )
            }
            Text(text, color = ink, style = DsType.body)
            if (action != null) {
                WordButton(action, onAction, if (strong) ink else colours.primary, Modifier.offset(x = -SIDE))
            }
        }
        if (onDismiss != null) DsIconButton(DsIcons.Close, words(R.string.common_dismiss), onDismiss)
    }
}

private fun Tone.usualIcon(): DsIcon = when (this) {
    Tone.NEUTRAL, Tone.INFO -> DsIcons.Info
    Tone.SUCCESS -> DsIcons.CheckCircle
    Tone.WARNING -> DsIcons.Warning
    Tone.ERROR -> DsIcons.Error
}

/** Says why there is nothing here and what to do next. [text] is a whole sentence. */
@Composable
fun DsEmpty(
    heading: String,
    modifier: Modifier = Modifier,
    text: String? = null,
    icon: DsIcon? = null,
    action: String? = null,
    onAction: () -> Unit = {}
) {
    Column(modifier.padding(vertical = DsTokens.space32).widthIn(max = 480.dp)) {
        if (icon != null) {
            // A sign has some room inside its square; without this it would stand further in than the words.
            DsIcon(
                icon,
                Modifier.offset(x = (-4).dp).padding(bottom = DsTokens.space12),
                size = 40.dp,
                colour = Ds.colours.muted
            )
        }
        Text(heading, Modifier.semantics { heading() }, style = DsType.titleS)
        if (text != null) {
            Text(text, Modifier.padding(top = DsTokens.space4), color = Ds.colours.muted, style = DsType.body)
        }
        if (action != null) DsButton(action, onAction, Modifier.padding(top = DsTokens.space16))
    }
}

/** One number and what it counts. */
data class Tile(val number: String, val label: String, val tone: Tone = Tone.NEUTRAL)

/** Two or three numbers that sum something up. Where their words do not fit beside each other, they become rows. */
@Composable
fun DsTiles(tiles: List<Tile>, modifier: Modifier = Modifier) {
    BoxWithConstraints(modifier.fillMaxWidth()) {
        if (fitBesideEachOther(tiles, maxWidth)) {
            Row(Modifier.height(IntrinsicSize.Max), Arrangement.spacedBy(DsTokens.space8)) {
                for (tile in tiles) {
                    Column(Modifier.weight(1f).fillMaxHeight().tile().padding(DsTokens.space12)) {
                        Number(tile)
                        Text(tile.label, color = Ds.colours.muted, style = DsType.body)
                    }
                }
            }
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space8)) {
                for (tile in tiles) {
                    Row(
                        Modifier.fillMaxWidth().tile().padding(
                            horizontal = DsTokens.space16,
                            vertical = DsTokens.space8
                        ),
                        Arrangement.spacedBy(DsTokens.space16),
                        Alignment.CenterVertically
                    ) {
                        Text(tile.label, Modifier.weight(1f), color = Ds.colours.muted, style = DsType.body)
                        Number(tile)
                    }
                }
            }
        }
    }
}

/** No number and no single word may be wider than its tile. */
@Composable
private fun fitBesideEachOther(tiles: List<Tile>, width: Dp): Boolean {
    val measurer = rememberTextMeasurer()
    val between = DsTokens.space8 * (tiles.size - 1) + DsTokens.space12 * 2 * tiles.size
    val room = with(LocalDensity.current) { ((width - between) / tiles.size).roundToPx() }
    return tiles.all { tile ->
        measurer.measure(tile.number, DsType.display).size.width <= room &&
            tile.label.split(' ').all { measurer.measure(it, DsType.body).size.width <= room }
    }
}

@Composable
private fun Modifier.tile(): Modifier =
    ground(Ds.colours.raised, DsShapes.m, Ds.colours.hairline).semantics(mergeDescendants = true) {}

@Composable
private fun Number(tile: Tile) {
    val colour = if (tile.tone == Tone.NEUTRAL) Ds.colours.onSurface else tile.tone.sign()
    Text(tile.number, color = colour, style = DsType.display)
}
