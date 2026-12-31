// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.content.Context
import android.graphics.Typeface
import android.graphics.fonts.FontStyle.FONT_SLANT_UPRIGHT
import androidx.annotation.FontRes
import androidx.compose.material3.Typography
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.AndroidFont
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontLoadingStrategy
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.unit.TextUnit
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/** The text styles, by the names of design-tokens/. */
object DsType {
    /** Noto Sans with Noto Sans Bengali behind it, so that one line may hold both scripts. */
    val family = FontFamily(
        TwoScripts(R.font.noto_sans_regular, R.font.noto_sans_bengali_regular, DsTokens.weightRegular),
        TwoScripts(R.font.noto_sans_semibold, R.font.noto_sans_bengali_semibold, DsTokens.weightStrong)
    )

    /** Numbers that a screen is about. */
    val display = style(DsTokens.typeDisplaySize, DsTokens.typeDisplayLine, DsTokens.typeDisplayWeight)
    val headlineL = style(DsTokens.typeHeadlineLSize, DsTokens.typeHeadlineLLine, DsTokens.typeHeadlineLWeight)

    /** The heading of a screen without a top bar title, such as a step of joining. */
    val headlineS = style(DsTokens.typeHeadlineSSize, DsTokens.typeHeadlineSLine, DsTokens.typeHeadlineSWeight)

    /** Titles of screens, questions, sheets and dialogs. */
    val title = style(DsTokens.typeTitleSize, DsTokens.typeTitleLine, DsTokens.typeTitleWeight)

    /** Headings inside a screen. */
    val titleS = style(DsTokens.typeTitleSSize, DsTokens.typeTitleSLine, DsTokens.typeTitleSWeight)

    /** Titles of rows and options. */
    val bodyL = style(DsTokens.typeBodyLSize, DsTokens.typeBodyLLine, DsTokens.typeBodyLWeight)
    val body = style(DsTokens.typeBodySize, DsTokens.typeBodyLine, DsTokens.typeBodyWeight)

    /** Buttons, labels of fields, states. */
    val label = style(DsTokens.typeLabelSize, DsTokens.typeLabelLine, DsTokens.typeLabelWeight)
    val caption = style(DsTokens.typeCaptionSize, DsTokens.typeCaptionLine, DsTokens.typeCaptionWeight)

    /** The same for parts of Material 3 that choose a style by themselves. */
    internal val material = Typography(
        displayLarge = display,
        displayMedium = display,
        displaySmall = display,
        headlineLarge = headlineL,
        headlineMedium = headlineL,
        headlineSmall = headlineS,
        titleLarge = title,
        titleMedium = titleS,
        titleSmall = label,
        bodyLarge = body,
        bodyMedium = body,
        bodySmall = caption,
        labelLarge = label,
        labelMedium = caption,
        labelSmall = caption
    )

    private fun style(size: TextUnit, line: Float, weight: FontWeight) = TextStyle(
        fontFamily = family,
        fontSize = size,
        fontWeight = weight,
        lineHeight = size * line,
        // Room above the first line and below the last as well: Bangla has signs over and under its letters.
        lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Center, LineHeightStyle.Trim.None),
        lineBreak = LineBreak.Paragraph,
        platformStyle = PlatformTextStyle(includeFontPadding = false)
    )
}

/** One weight of the two fonts as a single typeface: letters that the first lacks are drawn with the second. */
private class TwoScripts(@FontRes val latin: Int, @FontRes val bengali: Int, override val weight: FontWeight) :
    AndroidFont(FontLoadingStrategy.Blocking, Loader, FontVariation.Settings()) {
    override val style: FontStyle = FontStyle.Normal

    private object Loader : TypefaceLoader {
        override fun loadBlocking(context: Context, font: AndroidFont): Typeface {
            val (latin, bengali) = (font as TwoScripts).let { it.latin to it.bengali }
            return Typeface.CustomFallbackBuilder(context.family(latin))
                .addCustomFallback(context.family(bengali))
                .setStyle(android.graphics.fonts.FontStyle(font.weight.weight, FONT_SLANT_UPRIGHT))
                .build()
        }

        override suspend fun awaitLoad(context: Context, font: AndroidFont): Typeface = loadBlocking(context, font)

        private fun Context.family(@FontRes id: Int): android.graphics.fonts.FontFamily {
            val file = android.graphics.fonts.Font.Builder(resources, id).build()
            return android.graphics.fonts.FontFamily.Builder(file).build()
        }
    }
}
