// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import io.github.obhijatra.app.core.designsystem.tokens.DsSchemeDark
import io.github.obhijatra.app.core.designsystem.tokens.DsSchemeDarkHc
import io.github.obhijatra.app.core.designsystem.tokens.DsSchemeLight
import io.github.obhijatra.app.core.designsystem.tokens.DsSchemeLightHc
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/**
 * The colours of one scheme by what they are for, with the few sizes that high visibility changes. The values
 * come from design-tokens/, where every pair of text and ground is checked for contrast.
 */
@Immutable
class DsColours internal constructor(
    val dark: Boolean,
    val highVisibility: Boolean,
    /** The ground of a screen. */
    val surface: Color,
    /** One step above the ground: a quiet card, a dialog, a tile. */
    val raised: Color,
    /** Bars that stay in place while the content moves. */
    val bar: Color,
    /** Keys, tracks and other things that wait to be pressed or filled. */
    val key: Color,
    val onSurface: Color,
    /** Text and icons that support something more important. Still readable: 4.5 to 1. */
    val muted: Color,
    /** Edges of things that can be pressed or filled in. */
    val outline: Color,
    /** Lines that only part one thing from another. */
    val hairline: Color,
    val primary: Color,
    val onPrimary: Color,
    val tonal: Color,
    val onTonal: Color,
    /** The ground of what the person has chosen. */
    val selected: Color,
    val onSelected: Color,
    val error: Color,
    val onError: Color,
    val success: Color,
    val warning: Color,
    val tintNeutral: Color,
    val onTintNeutral: Color,
    val tintInfo: Color,
    val onTintInfo: Color,
    val tintSuccess: Color,
    val onTintSuccess: Color,
    val tintWarning: Color,
    val onTintWarning: Color,
    val tintError: Color,
    val onTintError: Color,
    /** The snackbar, which has to stand out on every ground. */
    val inverse: Color,
    val onInverse: Color,
    /** The ring round what a keyboard or a switch would press. */
    val focus: Color,
    /** What covers a screen behind a sheet; it lets a part of it through. */
    val scrim: Color,
    /** How thick the edges of buttons, fields and rows are. */
    val border: Dp,
    /** The edge of tinted areas: none, except where the tint itself is gone. */
    val tintBorder: Dp,
    /** The weight of text in rows and options. */
    val rowWeight: FontWeight
) {
    internal companion object {
        val Light = with(DsSchemeLight) {
            DsColours(
                dark = false,
                highVisibility = false,
                surface = colorSurface,
                raised = elevationE1Surface,
                bar = elevationE2Surface,
                key = elevationE3Surface,
                onSurface = colorOnSurface,
                muted = colorOnSurfaceVariant,
                outline = colorOutline,
                hairline = colorDivider,
                primary = colorPrimary,
                onPrimary = colorOnPrimary,
                tonal = colorSecondaryContainer,
                onTonal = colorOnSecondaryContainer,
                selected = colorTintSelected,
                onSelected = colorOnTintSelected,
                error = colorError,
                onError = colorOnError,
                success = colorSuccess,
                warning = colorWarning,
                tintNeutral = colorTintNeutral,
                onTintNeutral = colorOnTintNeutral,
                tintInfo = colorTintInfo,
                onTintInfo = colorOnTintInfo,
                tintSuccess = colorTintSuccess,
                onTintSuccess = colorOnTintSuccess,
                tintWarning = colorTintWarning,
                onTintWarning = colorOnTintWarning,
                tintError = colorTintError,
                onTintError = colorOnTintError,
                inverse = colorInverseSurface,
                onInverse = colorInverseOnSurface,
                focus = colorFocusRing,
                scrim = colorScrim.copy(alpha = DsTokens.scrimOpacity),
                border = sizeBorder,
                tintBorder = sizeTintBorder,
                rowWeight = weightHvLabel
            )
        }

        val Dark = with(DsSchemeDark) {
            DsColours(
                dark = true,
                highVisibility = false,
                surface = colorSurface,
                raised = elevationE1Surface,
                bar = elevationE2Surface,
                key = elevationE3Surface,
                onSurface = colorOnSurface,
                muted = colorOnSurfaceVariant,
                outline = colorOutline,
                hairline = colorDivider,
                primary = colorPrimary,
                onPrimary = colorOnPrimary,
                tonal = colorSecondaryContainer,
                onTonal = colorOnSecondaryContainer,
                selected = colorTintSelected,
                onSelected = colorOnTintSelected,
                error = colorError,
                onError = colorOnError,
                success = colorSuccess,
                warning = colorWarning,
                tintNeutral = colorTintNeutral,
                onTintNeutral = colorOnTintNeutral,
                tintInfo = colorTintInfo,
                onTintInfo = colorOnTintInfo,
                tintSuccess = colorTintSuccess,
                onTintSuccess = colorOnTintSuccess,
                tintWarning = colorTintWarning,
                onTintWarning = colorOnTintWarning,
                tintError = colorTintError,
                onTintError = colorOnTintError,
                inverse = colorInverseSurface,
                onInverse = colorInverseOnSurface,
                focus = colorFocusRing,
                scrim = colorScrim.copy(alpha = DsTokens.scrimOpacity),
                border = sizeBorder,
                tintBorder = sizeTintBorder,
                rowWeight = weightHvLabel
            )
        }

        val LightHighVisibility = with(DsSchemeLightHc) {
            DsColours(
                dark = false,
                highVisibility = true,
                surface = colorSurface,
                raised = elevationE1Surface,
                bar = elevationE2Surface,
                key = elevationE3Surface,
                onSurface = colorOnSurface,
                muted = colorOnSurfaceVariant,
                outline = colorOutline,
                hairline = colorDivider,
                primary = colorPrimary,
                onPrimary = colorOnPrimary,
                tonal = colorSecondaryContainer,
                onTonal = colorOnSecondaryContainer,
                selected = colorTintSelected,
                onSelected = colorOnTintSelected,
                error = colorError,
                onError = colorOnError,
                success = colorSuccess,
                warning = colorWarning,
                tintNeutral = colorTintNeutral,
                onTintNeutral = colorOnTintNeutral,
                tintInfo = colorTintInfo,
                onTintInfo = colorOnTintInfo,
                tintSuccess = colorTintSuccess,
                onTintSuccess = colorOnTintSuccess,
                tintWarning = colorTintWarning,
                onTintWarning = colorOnTintWarning,
                tintError = colorTintError,
                onTintError = colorOnTintError,
                inverse = colorInverseSurface,
                onInverse = colorInverseOnSurface,
                focus = colorFocusRing,
                scrim = colorScrim.copy(alpha = DsTokens.scrimOpacity),
                border = sizeBorder,
                tintBorder = sizeTintBorder,
                rowWeight = weightHvLabel
            )
        }

        val DarkHighVisibility = with(DsSchemeDarkHc) {
            DsColours(
                dark = true,
                highVisibility = true,
                surface = colorSurface,
                raised = elevationE1Surface,
                bar = elevationE2Surface,
                key = elevationE3Surface,
                onSurface = colorOnSurface,
                muted = colorOnSurfaceVariant,
                outline = colorOutline,
                hairline = colorDivider,
                primary = colorPrimary,
                onPrimary = colorOnPrimary,
                tonal = colorSecondaryContainer,
                onTonal = colorOnSecondaryContainer,
                selected = colorTintSelected,
                onSelected = colorOnTintSelected,
                error = colorError,
                onError = colorOnError,
                success = colorSuccess,
                warning = colorWarning,
                tintNeutral = colorTintNeutral,
                onTintNeutral = colorOnTintNeutral,
                tintInfo = colorTintInfo,
                onTintInfo = colorOnTintInfo,
                tintSuccess = colorTintSuccess,
                onTintSuccess = colorOnTintSuccess,
                tintWarning = colorTintWarning,
                onTintWarning = colorOnTintWarning,
                tintError = colorTintError,
                onTintError = colorOnTintError,
                inverse = colorInverseSurface,
                onInverse = colorInverseOnSurface,
                focus = colorFocusRing,
                scrim = colorScrim.copy(alpha = DsTokens.scrimOpacity),
                border = sizeBorder,
                tintBorder = sizeTintBorder,
                rowWeight = weightHvLabel
            )
        }

        fun of(dark: Boolean, highVisibility: Boolean): DsColours = when {
            dark && highVisibility -> DarkHighVisibility
            dark -> Dark
            highVisibility -> LightHighVisibility
            else -> Light
        }
    }
}
