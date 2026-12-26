// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp

/** Can be pressed, with Android's own answer to a finger. */
@Composable
internal fun Modifier.pressable(role: Role? = null, enabled: Boolean = true, onClick: () -> Unit): Modifier =
    clickable(interactionSource = null, indication = ripple(), enabled = enabled, role = role, onClick = onClick)

/** Fills the ground. In high visibility, where tints are gone, an [edge] keeps the area apart from the rest. */
@Composable
internal fun Modifier.ground(colour: Color, shape: Shape = RectangleShape, edge: Color? = null): Modifier {
    val width = Ds.colours.tintBorder
    val filled = background(colour, shape)
    return if (edge == null || width == 0.dp) filled else filled.border(width, edge, shape)
}
