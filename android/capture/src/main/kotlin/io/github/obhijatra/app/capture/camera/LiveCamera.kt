// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.camera

import androidx.camera.compose.CameraXViewfinder
import androidx.camera.core.UseCase
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LocalLifecycleOwner
import io.github.obhijatra.app.capture.CameraControl
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.core.strings.R

/**
 * What the camera sees, with its light and the way to the phone's other camera. The camera is on only while this is on
 * the screen and the app is in front, and it is given back at once afterwards.
 *
 * [use] is what the picture is for besides being seen: reading codes or taking a photo. [near] is for small things
 * held close: a camera that cannot focus sees them sharp only from further away, so it is brought closer.
 */
@Composable
internal fun LiveCamera(
    use: UseCase,
    camera: CameraOnScreen,
    modifier: Modifier = Modifier,
    front: Boolean = false,
    near: Boolean = false,
    overlay: @Composable BoxScope.() -> Unit = {}
) {
    val context = LocalContext.current
    val owner = LocalLifecycleOwner.current
    var wantsFront by rememberSaveable(front) { mutableStateOf(front) }
    LaunchedEffect(use, owner, wantsFront) {
        camera.show(context.applicationContext, owner, wantsFront, use, near)
    }
    CameraFrame(camera, onOther = { wantsFront = !wantsFront }, modifier = modifier) {
        camera.request?.let { request ->
            CameraXViewfinder(
                surfaceRequest = request,
                modifier = Modifier.fillMaxSize(),
                onStreamStateChanged = camera::streams,
                isTapToFocusEnabled = true,
                isPinchToZoomEnabled = true
            )
        }
        overlay()
    }
}

/** The frame around the picture, which knows nothing of CameraX, so that it can be tested without a camera. */
@Composable
internal fun CameraFrame(
    camera: CameraStatus,
    onOther: () -> Unit,
    modifier: Modifier = Modifier,
    picture: @Composable BoxScope.() -> Unit
) {
    val look = LocalCaptureLook.current
    val label = stringResource(R.string.fill_camera_view)
    val ground = MaterialTheme.colorScheme.surfaceContainerHighest
    Box(modifier.clipToBounds().background(ground), Alignment.Center) {
        Box(Modifier.matchParentSize().semantics { contentDescription = label }, Alignment.Center, content = picture)
        when (camera.phase) {
            CameraPhase.Opening -> CircularProgressIndicator()

            // Laid over the picture, which stays: CameraX draws into the same place when the camera comes back.
            CameraPhase.None -> Box(Modifier.matchParentSize().background(ground).padding(16.dp), Alignment.Center) {
                look.notice(stringResource(R.string.fill_camera_none), Modifier)
            }

            CameraPhase.On -> Unit
        }
        Row(Modifier.align(Alignment.BottomEnd).padding(8.dp), Arrangement.spacedBy(8.dp)) {
            if (camera.hasOther) {
                val other = stringResource(R.string.android_capture_camera_other)
                look.cameraButton(CameraControl.OtherCamera, other, false, onOther)
            }
            camera.light?.let { on ->
                look.cameraButton(CameraControl.Light, stringResource(R.string.fill_torch), on) { camera.light(!on) }
            }
        }
    }
}
