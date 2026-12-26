// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.place

import android.app.Application
import android.provider.Settings
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.performClick
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.assertEasyToPress
import io.github.obhijatra.app.capture.show
import io.github.obhijatra.app.capture.words
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class LocationSwitchedOffTest {
    @get:Rule
    val compose = createComposeRule()

    @Test
    fun itSaysWhatIsWrongAndLeadsToTheSwitch() {
        compose.show { LocationSwitchedOff() }
        compose.words(R.string.android_capture_place_off).assertIsDisplayed()
        compose.assertEasyToPress()
        compose.words(R.string.android_capture_place_switch_on).performClick()
        val app = shadowOf(ApplicationProvider.getApplicationContext<Application>())
        assertEquals(Settings.ACTION_LOCATION_SOURCE_SETTINGS, app.nextStartedActivity.action)
    }
}
