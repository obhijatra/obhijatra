// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalContentColor
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.graphics.vector.group
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/** One sign, and its filled drawing for "this is the chosen one" if it has one. See [DsIcons]. */
@Immutable
class DsIcon internal constructor(
    private val path: String,
    private val chosen: String? = null,
    private val mirrored: Boolean = false
) {
    // Reading a path takes a moment, so it is done when the sign is first drawn, and once.
    internal val plain: ImageVector by lazy(LazyThreadSafetyMode.PUBLICATION) { vector(path) }
    internal val filled: ImageVector by lazy(LazyThreadSafetyMode.PUBLICATION) { chosen?.let(::vector) ?: plain }

    private fun vector(path: String): ImageVector =
        ImageVector.Builder("DsIcon", 24.dp, 24.dp, SIDE, SIDE, autoMirror = mirrored)
            // Google draws its symbols above the line that Android measures from.
            .group(translationY = SIDE) {
                addPath(PathParser().parsePathString(path).toNodes(), fill = SolidColor(Color.Black))
            }
            .build()

    private companion object {
        const val SIDE = 960f
    }
}

/**
 * Draws a sign in the colour of the text around it. It says nothing to a screen reader: the words beside it do,
 * and a button without words is a [DsIconButton], which asks for a label.
 */
@Composable
fun DsIcon(
    icon: DsIcon,
    modifier: Modifier = Modifier,
    size: Dp = DsTokens.sizeIcon,
    filled: Boolean = false,
    colour: Color = LocalContentColor.current
) {
    Icon(if (filled) icon.filled else icon.plain, contentDescription = null, modifier.size(size), tint = colour)
}

/** The size of a sign that belongs to a line of text and grows with it. */
@Composable
internal fun besideText(size: Dp = 20.dp): Dp = size * LocalDensity.current.fontScale.coerceIn(1f, 1.6f)
