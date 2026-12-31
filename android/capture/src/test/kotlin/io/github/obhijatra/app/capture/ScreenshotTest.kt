// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture

import android.Manifest.permission.CAMERA
import android.app.Application
import androidx.compose.foundation.Image
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.camera.CameraFrame
import io.github.obhijatra.app.capture.camera.CameraPhase
import io.github.obhijatra.app.capture.camera.FakeCamera
import io.github.obhijatra.app.capture.code.CodeWatcher
import io.github.obhijatra.app.capture.code.ScanFrame
import io.github.obhijatra.app.capture.code.Scanning
import io.github.obhijatra.app.capture.permission.PermissionGate
import io.github.obhijatra.app.capture.permission.PermissionReason
import io.github.obhijatra.app.capture.photo.RawPhoto
import io.github.obhijatra.app.capture.photo.TakingPhoto
import io.github.obhijatra.app.capture.place.LocationSwitchedOff
import io.github.obhijatra.app.core.strings.R
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** Every screen, on an ordinary phone and on a small one with large text, in both languages. */
@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class ScreenshotTest {
    @get:Rule
    val compose = createComposeRule()

    private val app = shadowOf(ApplicationProvider.getApplicationContext<Application>())
    private var screen by mutableStateOf<@Composable () -> Unit>({})

    @Composable
    private fun ColumnScope.Camera(overlay: @Composable () -> Unit = {}) {
        val camera = remember { FakeCamera(CameraPhase.On, light = false, hasOther = true) }
        CameraFrame(camera, {}, Modifier.weight(1f).fillMaxWidth()) {
            val view = remember { Samples.bitmap(300, 400).asImageBitmap() }
            Image(view, null, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
            overlay()
        }
    }

    @Composable
    private fun Typing() = TextButton({}, Modifier.fillMaxWidth()) { Text("…") }

    private fun screens(): Map<String, @Composable () -> Unit> = mapOf(
        "scan" to
            {
                Gate(PermissionReason.ScanCode) {
                    Scanning(CodeWatcher({ error("") }, { 0 }), {}) { Camera { ScanFrame() } }
                }
            },
        "photo" to { Gate(PermissionReason.TakePhoto) { Photo() } },
        "place-off" to { LocationSwitchedOff() }
    )

    @Composable
    private fun Gate(reason: PermissionReason, content: @Composable () -> Unit) =
        PermissionGate(reason, otherWay = { Typing() }, content = content)

    @Composable
    private fun Photo() = TakingPhoto(1280, true, { RawPhoto(Samples.packed(600, 800), 0) }, {}) { Camera() }

    private fun photographAll(variant: String, textSize: Float) {
        compose.setContent {
            CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density, textSize)) {
                MaterialTheme(if (isSystemInDarkTheme()) darkColorScheme() else lightColorScheme()) {
                    Surface(Modifier.fillMaxSize()) { Column(Modifier.padding(16.dp)) { key(screen) { screen() } } }
                }
            }
        }

        fun take(name: String, content: @Composable () -> Unit) {
            compose.runOnUiThread { screen = content }
            compose.assertEasyToPress()
            compose.photograph("$variant-$name")
        }
        PermissionReason.entries.forEach { take("ask-${it.name}") { Gate(it) {} } }
        app.grantPermissions(CAMERA)
        screens().forEach(::take)
        take("photo-look") { Gate(PermissionReason.TakePhoto) { Photo() } }
        compose.words(R.string.fill_photo_take).performClick()
        val photo = hasContentDescription(words(R.string.fill_photo_given))
        compose.waitUntil(5000) { compose.onAllNodes(photo).fetchSemanticsNodes().isNotEmpty() }
        compose.assertEasyToPress()
        compose.photograph("$variant-photo-look")
    }

    @Test
    @Config(qualifiers = "en-w360dp-h800dp-xhdpi")
    fun english() = photographAll("en", 1f)

    @Test
    @Config(qualifiers = "bn-w360dp-h800dp-night-xhdpi")
    fun banglaInTheDark() = photographAll("bn", 1f)

    @Test
    @Config(qualifiers = "en-w320dp-h640dp-xhdpi")
    fun englishWithLargeText() = photographAll("en-large", 2f)

    @Test
    @Config(qualifiers = "bn-w320dp-h640dp-xhdpi")
    fun banglaWithLargeText() = photographAll("bn-large", 2f)
}
