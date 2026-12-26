// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.app.UiModeManager
import android.content.Context
import android.content.res.Configuration
import android.os.Build
import android.provider.Settings
import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.tween
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/**
 * How the app looks on this phone, as the person has chosen it. Null follows the phone.
 *
 * @property textPercent how large text is, in per cent of what the phone is set to; see [TEXT_SIZES].
 */
@Immutable
data class Appearance(val dark: Boolean? = null, val highVisibility: Boolean? = null, val textPercent: Int = 100) {
    companion object {
        val TEXT_SIZES = listOf(100, 115, 130, 160, 200)

        /** What was chosen before. It is needed before a PIN is entered, so it is kept outside the vault. */
        fun kept(context: Context): Appearance = with(settings(context)) {
            Appearance(
                dark = if (contains(DARK)) getBoolean(DARK, false) else null,
                highVisibility = if (contains(HIGH_VISIBILITY)) getBoolean(HIGH_VISIBILITY, false) else null,
                textPercent = getInt(TEXT, 100).takeIf { it in TEXT_SIZES } ?: 100
            )
        }

        fun keep(context: Context, appearance: Appearance) {
            val editor = settings(context).edit().clear().putInt(TEXT, appearance.textPercent)
            appearance.dark?.let { editor.putBoolean(DARK, it) }
            appearance.highVisibility?.let { editor.putBoolean(HIGH_VISIBILITY, it) }
            editor.apply()
        }

        private const val DARK = "dark"
        private const val HIGH_VISIBILITY = "high_visibility"
        private const val TEXT = "text_percent"

        private fun settings(context: Context) =
            context.getSharedPreferences("obhijatra.appearance", Context.MODE_PRIVATE)
    }
}

/** The colours and the motion in use; sizes and spaces are in [DsTokens], text styles in [DsType]. */
object Ds {
    val colours: DsColours
        @Composable @ReadOnlyComposable
        get() = LocalDsColours.current

    /** True when the phone asks for less motion ("Remove animations"). Nothing may then move by itself. */
    val still: Boolean
        @Composable @ReadOnlyComposable
        get() = LocalStill.current

    /** How something moves or changes its size. */
    @Composable
    @ReadOnlyComposable
    fun <T> movement(milliseconds: Int = DsTokens.motionSpatialDefault): FiniteAnimationSpec<T> =
        tween(if (still) 0 else milliseconds, easing = DsTokens.easeStandard)

    /** How something appears, fades or changes its colour. This stays, but short, where motion is unwanted. */
    @Composable
    @ReadOnlyComposable
    fun <T> fade(): FiniteAnimationSpec<T> =
        tween(if (still) DsTokens.motionReducedEffectsDefault else DsTokens.motionEffectsDefault)
}

object DsShapes {
    val xs = RoundedCornerShape(DsTokens.radiusXs)
    val s = RoundedCornerShape(DsTokens.radiusS)
    val m = RoundedCornerShape(DsTokens.radiusM)
    val l = RoundedCornerShape(DsTokens.radiusL)
    val xl = RoundedCornerShape(DsTokens.radiusXl)
    val full = RoundedCornerShape(percent = 50)
}

private val LocalDsColours = staticCompositionLocalOf { DsColours.Light }
private val LocalStill = staticCompositionLocalOf { false }

/** Everything on screen stands inside this. Colours are the app's own on every phone, never the wallpaper's. */
@Composable
fun DsTheme(appearance: Appearance = Appearance(), content: @Composable () -> Unit) {
    val context = LocalContext.current
    val configuration = LocalConfiguration.current
    val dark = appearance.dark ?: isSystemInDarkTheme()
    val highVisibility = appearance.highVisibility ?: remember(configuration) { asksForContrast(context) }
    val colours = DsColours.of(dark, highVisibility)
    val still = remember(configuration) { asksForStillness(context) }
    val density = if (appearance.textPercent == 100) {
        LocalDensity.current
    } else {
        remember(configuration, appearance.textPercent) { enlarged(context, appearance.textPercent) }
    }
    val scheme = remember(colours) { colours.forMaterial() }
    MaterialTheme(colorScheme = scheme, shapes = MATERIAL_SHAPES, typography = DsType.material) {
        CompositionLocalProvider(
            LocalDsColours provides colours,
            LocalStill provides still,
            LocalDensity provides density,
            LocalContentColor provides colours.onSurface,
            LocalTextStyle provides DsType.body,
            content = content
        )
    }
}

private val MATERIAL_SHAPES = Shapes(DsShapes.xs, DsShapes.s, DsShapes.m, DsShapes.l, DsShapes.xl)

private fun asksForContrast(context: Context): Boolean {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE &&
        context.getSystemService(UiModeManager::class.java).contrast >= 0.5f
    ) {
        return true
    }
    // "High contrast text" under Accessibility; some makers lock their own settings away.
    return runCatching { Settings.Secure.getInt(context.contentResolver, "high_text_contrast_enabled", 0) == 1 }
        .getOrDefault(false)
}

private fun asksForStillness(context: Context): Boolean =
    Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f

/** Goes through the phone's own way of enlarging, which on newer phones lets headings grow less than small text. */
private fun enlarged(context: Context, percent: Int): Density {
    val configuration = Configuration()
    configuration.fontScale = context.resources.configuration.fontScale * percent / 100
    return Density(context.createConfigurationContext(configuration))
}

private fun DsColours.forMaterial(): ColorScheme = (if (dark) darkColorScheme() else lightColorScheme()).copy(
    primary = primary,
    onPrimary = onPrimary,
    primaryContainer = tonal,
    onPrimaryContainer = onTonal,
    inversePrimary = onInverse,
    secondary = primary,
    onSecondary = onPrimary,
    secondaryContainer = tonal,
    onSecondaryContainer = onTonal,
    tertiary = primary,
    onTertiary = onPrimary,
    tertiaryContainer = tonal,
    onTertiaryContainer = onTonal,
    background = surface,
    onBackground = onSurface,
    surface = surface,
    onSurface = onSurface,
    surfaceVariant = key,
    onSurfaceVariant = muted,
    surfaceTint = primary,
    inverseSurface = inverse,
    inverseOnSurface = onInverse,
    error = error,
    onError = onError,
    errorContainer = tintError,
    onErrorContainer = onTintError,
    outline = outline,
    outlineVariant = hairline,
    // Material makes it transparent by itself.
    scrim = scrim.copy(alpha = 1f),
    surfaceBright = surface,
    surfaceDim = key,
    surfaceContainerLowest = surface,
    surfaceContainerLow = raised,
    surfaceContainer = bar,
    surfaceContainerHigh = bar,
    surfaceContainerHighest = key
)
