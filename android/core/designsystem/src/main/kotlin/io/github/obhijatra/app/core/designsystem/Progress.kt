// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.progressSemantics
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.formats

/**
 * How far something has come.
 *
 * @param share from 0 to 1; null when nobody knows how long it will take.
 * @param amount the same in numbers people know, "12 of 30 MB"; the default is per cent.
 */
@Composable
fun DsProgress(
    label: String,
    share: Float?,
    modifier: Modifier = Modifier,
    amount: String? = null,
    note: String? = null
) {
    val done = share?.coerceIn(0f, 1f)
    val words = amount ?: done?.let { formats().percent(it.toDouble()) }
    Column(modifier.fillMaxWidth()) {
        FlowRow(
            Modifier.fillMaxWidth().clearAndSetSemantics {},
            horizontalArrangement = Arrangement.spacedBy(DsTokens.space16),
            maxItemsInEachRow = if (largeText()) 1 else 2
        ) {
            Text(label, Modifier.weight(1f), style = DsType.label)
            if (words != null) Text(words, color = Ds.colours.muted, style = DsType.caption)
        }
        DsProgressLine(
            done,
            Modifier.padding(top = DsTokens.space8).semantics {
                contentDescription = label
                if (words != null) stateDescription = words
            }
        )
        if (note != null) {
            Text(note, Modifier.padding(top = DsTokens.space4), color = Ds.colours.muted, style = DsType.caption)
        }
    }
}

/** Only the line, for the top of a form: say in semantics what it stands for. */
@Composable
fun DsProgressLine(share: Float?, modifier: Modifier = Modifier) {
    val colours = Ds.colours
    val track = modifier
        .fillMaxWidth()
        .height(if (colours.highVisibility) 10.dp else 6.dp)
        .clip(DsShapes.full)
        .background(colours.key)
        .border(colours.tintBorder, if (colours.highVisibility) colours.outline else Color.Transparent, DsShapes.full)
    when {
        share != null -> Box(track.progressSemantics(share)) {
            Box(Modifier.fillMaxWidth(share).fillMaxHeight().background(colours.primary, DsShapes.full))
        }

        // Nothing may move, so the line only shows that something is going on.
        Ds.still -> Box(track.progressSemantics().background(colours.primary.copy(alpha = 0.5f)))

        else -> LinearProgressIndicator(
            track,
            color = colours.primary,
            trackColor = Color.Transparent,
            strokeCap = StrokeCap.Round,
            gapSize = 0.dp
        )
    }
}

/** For a wait of a second or two. A longer one deserves a [DsProgress] with a number. */
@Composable
fun DsSpinner(modifier: Modifier = Modifier, size: Dp = 32.dp, label: String? = null) {
    val said = modifier.semantics { if (label != null) contentDescription = label }
    if (Ds.still) {
        DsIcon(DsIcons.HourglassEmpty, said, size)
    } else {
        CircularProgressIndicator(
            said.size(size),
            color = LocalContentColor.current,
            strokeWidth = size / 11,
            trackColor = Color.Transparent,
            strokeCap = StrokeCap.Round
        )
    }
}

/** The whole of a screen or a sheet is on its way. */
@Composable
fun DsLoading(label: String, modifier: Modifier = Modifier) {
    Row(
        modifier.padding(vertical = DsTokens.space24),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space12),
        verticalAlignment = Alignment.CenterVertically
    ) {
        DsSpinner(size = 24.dp)
        Text(label, color = Ds.colours.muted, style = DsType.body)
    }
}
