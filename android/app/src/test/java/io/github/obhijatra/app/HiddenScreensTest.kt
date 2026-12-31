// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.view.WindowManager.LayoutParams.FLAG_SECURE
import androidx.compose.ui.test.junit4.v2.createEmptyComposeRule
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

/** Only a release does this, so it is the tests of the release that prove it. */
@RunWith(AndroidJUnit4::class)
@Config(sdk = [36], application = MadeUpObhijatra::class)
class HiddenScreensTest {
    /** Holds the clock of what moves on the screen, for which Robolectric would wait for ever. */
    @get:Rule
    val compose = createEmptyComposeRule()

    @Test
    fun answersStayOutOfPicturesOfTheScreen() {
        // Test builds may be photographed: the pictures of the tests on an emulator are.
        val expected = if (BuildConfig.DEBUG) 0 else FLAG_SECURE
        ActivityScenario.launch(MainActivity::class.java).use { window ->
            window.onActivity { assertEquals(expected, it.window.attributes.flags and FLAG_SECURE) }
        }
    }
}
