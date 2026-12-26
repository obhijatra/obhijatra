// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.FilledIconToggleButton
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

/** What can be pressed on top of the camera's picture. */
enum class CameraControl { Light, OtherCamera }

/**
 * The parts that the screens here are built from. The app gives its own through [LocalCaptureLook]; until then they
 * are plain Material 3. Every button needs at least 48 dp.
 */
@Immutable
class CaptureLook(
    /** What the person most likely wants. */
    val mainButton: @Composable (text: String, onClick: () -> Unit, modifier: Modifier, enabled: Boolean) -> Unit =
        { text, onClick, modifier, enabled -> Button(onClick, modifier, enabled) { Text(text) } },
    val otherButton: @Composable (text: String, onClick: () -> Unit, modifier: Modifier) -> Unit =
        { text, onClick, modifier -> OutlinedButton(onClick, modifier) { Text(text) } },
    /** A round button on the camera's picture; [on] is false for one that is not a switch. */
    val cameraButton: @Composable (control: CameraControl, label: String, on: Boolean, onClick: () -> Unit) -> Unit =
        { control, label, on, onClick -> PlainCameraButton(control, label, on, onClick) },
    /** Something that went wrong or stands in the way; read out when it appears. */
    val notice: @Composable (text: String, modifier: Modifier) -> Unit =
        { text, modifier -> PlainNotice(text, modifier) }
)

/** The look of the screens in this module. */
val LocalCaptureLook = staticCompositionLocalOf { CaptureLook() }

@Composable
private fun PlainCameraButton(control: CameraControl, label: String, on: Boolean, onClick: () -> Unit) {
    FilledIconToggleButton(checked = on, onCheckedChange = { onClick() }) {
        val icon = when (control) {
            CameraControl.Light -> R.drawable.capture_light
            CameraControl.OtherCamera -> R.drawable.capture_other_camera
        }
        Icon(painterResource(icon), contentDescription = label)
    }
}

@Composable
private fun PlainNotice(text: String, modifier: Modifier) {
    Card(modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite }) {
        Text(text, Modifier.padding(16.dp))
    }
}
