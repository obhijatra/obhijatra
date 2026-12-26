// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.camera

import androidx.camera.core.ImageCapture
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.assertEasyToPress
import io.github.obhijatra.app.capture.show
import io.github.obhijatra.app.capture.words
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

/** A camera that is not there. */
internal class FakeCamera(phase: CameraPhase, light: Boolean? = null, override val hasOther: Boolean = false) :
    CameraStatus {
    override var phase by mutableStateOf(phase)
    override var light by mutableStateOf(light)
        private set

    override fun light(on: Boolean) {
        light = on
    }
}

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class CameraFrameTest {
    @get:Rule
    val compose = createComposeRule()

    private fun button(id: Int) = compose.onNodeWithContentDescription(words(id))

    private fun show(camera: CameraStatus, onOther: () -> Unit = {}) = compose.show {
        CameraFrame(camera, onOther, Modifier.fillMaxSize()) { Text("The picture") }
    }

    @Test
    fun theLightAndTheOtherCameraCanBeReached() {
        var others = 0
        show(FakeCamera(CameraPhase.On, light = false, hasOther = true)) { others++ }
        compose.assertEasyToPress()
        button(R.string.fill_torch).assertIsOff().performClick().assertIsOn().performClick().assertIsOff()
        button(R.string.android_capture_camera_other).performClick()
        assertEquals(1, others)
        button(R.string.fill_camera_view).assertIsDisplayed()
    }

    @Test
    fun aPhoneWithoutThemDoesNotOfferThem() {
        show(FakeCamera(CameraPhase.On))
        button(R.string.fill_torch).assertDoesNotExist()
        button(R.string.android_capture_camera_other).assertDoesNotExist()
    }

    @Test
    fun aCameraThatComesBackIsShownAgain() {
        val camera = FakeCamera(CameraPhase.None)
        show(camera)
        compose.words(R.string.fill_camera_none).assertIsDisplayed()
        camera.phase = CameraPhase.On
        compose.words(R.string.fill_camera_none).assertDoesNotExist()
        compose.onNode(hasText("The picture")).assertIsDisplayed()
    }

    @Test
    fun aPhoneWithoutACameraSaysSo() {
        val camera = CameraOnScreen()
        compose.show { LiveCamera(remember { ImageCapture.Builder().build() }, camera, Modifier.fillMaxSize()) }
        compose.waitUntil(20_000) { camera.phase == CameraPhase.None }
        compose.words(R.string.fill_camera_none).assertIsDisplayed()
    }

    @Test
    fun aCameraThatCannotFocusIsBroughtCloserAsFarAsItCan() {
        assertEquals(listOf(1f, 1.5f, 2f), listOf(1f, 1.5f, 8f).map(::zoomForNear))
    }
}
