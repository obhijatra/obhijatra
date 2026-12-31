// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.app.Application
import android.content.Context
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.input.InputModeManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What the phone asks for, what the person has chosen, and what becomes of both. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "w360dp-h800dp-xhdpi")
class ThemeTest {
    private val phone: Application get() = RuntimeEnvironment.getApplication()

    private fun <T> inTheme(appearance: Appearance = Appearance(), read: @Composable () -> T): T {
        val seen = mutableListOf<T>()
        runComposeUiTest {
            setContent { DsTheme(appearance) { seen += read() } }
            waitForIdle()
        }
        return seen.last()
    }

    @Test
    fun followsThePhoneUnlessSomethingIsChosen() {
        assertFalse(inTheme { Ds.colours }.dark)
        assertTrue(inTheme(Appearance(dark = true)) { Ds.colours }.dark)
        RuntimeEnvironment.setQualifiers("+night")
        assertTrue(inTheme { Ds.colours }.dark)
        assertFalse(inTheme(Appearance(dark = false)) { Ds.colours }.dark)
    }

    @Test
    fun contrastIsRaisedWhenThePhoneAsksForIt() {
        assertFalse(inTheme { Ds.colours }.highVisibility)
        Settings.Secure.putInt(phone.contentResolver, "high_text_contrast_enabled", 1)
        assertTrue(inTheme { Ds.colours }.highVisibility)
        assertFalse(inTheme(Appearance(highVisibility = false)) { Ds.colours }.highVisibility)
    }

    @Test
    fun nothingMovesWhenAnimationsAreRemoved() {
        assertFalse(inTheme { Ds.still })
        Settings.Global.putFloat(phone.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 0f)
        assertTrue(inTheme { Ds.still })
    }

    @Test
    fun textGrowsFromThePhonesOwnSize() {
        RuntimeEnvironment.setFontScale(1.3f)
        assertEquals(1.3f, inTheme { LocalDensity.current.fontScale }, 0.001f)
        assertEquals(1.95f, inTheme(Appearance(textPercent = 150)) { LocalDensity.current.fontScale }, 0.001f)
        val size = inTheme(Appearance(textPercent = 200)) { with(LocalDensity.current) { 16.sp.toDp() } }
        assertTrue("16 sp became $size", size > 30.dp)
    }

    @Test
    fun theChoiceIsKept() {
        assertEquals(Appearance(), Appearance.kept(phone))
        val chosen = Appearance(dark = false, highVisibility = true, textPercent = 130)
        Appearance.keep(phone, chosen)
        assertEquals(chosen, Appearance.kept(phone))
        Appearance.keep(phone, Appearance())
        assertEquals(Appearance(), Appearance.kept(phone))
        // A size that a later version may drop must not make text unreadable.
        val file = phone.getSharedPreferences("obhijatra.appearance", Context.MODE_PRIVATE)
        file.edit().putInt("text_percent", 7).apply()
        assertEquals(100, Appearance.kept(phone).textPercent)
    }

    @Test
    fun textCanBeReadOnEveryGround() {
        for (dark in listOf(false, true)) {
            for (high in listOf(false, true)) {
                val c = DsColours.of(dark, high)
                val pairs = listOf(
                    c.onSurface to c.surface, c.onSurface to c.raised, c.onSurface to c.bar, c.onSurface to c.key,
                    c.onSurface to c.selected, c.onSelected to c.selected, c.muted to c.surface, c.muted to c.raised,
                    c.muted to c.bar, c.primary to c.surface, c.primary to c.bar, c.onPrimary to c.primary,
                    c.onTonal to c.tonal, c.error to c.surface, c.onError to c.error, c.onInverse to c.inverse,
                    c.onTintNeutral to c.tintNeutral, c.onTintInfo to c.tintInfo, c.onTintSuccess to c.tintSuccess,
                    c.onTintWarning to c.tintWarning, c.onTintError to c.tintError
                )
                for ((i, pair) in pairs.withIndex()) {
                    val contrast = contrast(pair.first, pair.second)
                    assertTrue("pair $i, dark $dark, high $high: $contrast", contrast >= if (high) 7f else 4.5f)
                }
                for (line in listOf(c.outline to c.surface, c.focus to c.surface, c.primary to c.key)) {
                    assertTrue("$line, dark $dark, high $high", contrast(line.first, line.second) >= 3f)
                }
            }
        }
    }

    private fun contrast(a: Color, b: Color): Float {
        val (light, dark) = listOf(a.luminance(), b.luminance()).sortedDescending()
        return (light + 0.05f) / (dark + 0.05f)
    }

    @Test
    fun aKeyboardSeesWhereItIs() = runComposeUiTest {
        val focus = FocusRequester()
        lateinit var mode: InputModeManager
        setContent {
            mode = LocalInputModeManager.current
            DsTheme {
                Box(Modifier.size(100.dp).background(Color.White).testTag("around"), Alignment.Center) {
                    DsIconButton(DsIcons.Lock, "Lock", {}, Modifier.focusRequester(focus))
                }
            }
        }

        // The ring stands 2 dp outside the button, which begins at 26 dp.
        fun ring() = onNodeWithTag("around").captureToImage().asAndroidBitmap().getColor(23 * 2, 100).toArgb()
        val before = ring()
        runOnIdle {
            mode.requestInputMode(InputMode.Keyboard)
            focus.requestFocus()
        }
        waitForIdle()
        assertTrue("nothing changed", before != ring())
    }
}
