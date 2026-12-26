// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.photo

import android.content.Context
import android.util.Size
import android.view.OrientationEventListener
import android.view.Surface
import androidx.activity.compose.BackHandler
import androidx.camera.core.ImageCapture
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.core.resolutionselector.ResolutionStrategy
import androidx.camera.core.takePicture
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.retain.retain
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.capture.camera.CameraOnScreen
import io.github.obhijatra.app.capture.camera.CameraPhase
import io.github.obhijatra.app.capture.camera.LiveCamera
import io.github.obhijatra.app.capture.permission.PermissionGate
import io.github.obhijatra.app.capture.permission.PermissionReason
import io.github.obhijatra.app.capture.picture.JPEG_QUALITY
import io.github.obhijatra.app.capture.picture.PictureWish
import io.github.obhijatra.app.core.strings.R
import kotlinx.coroutines.launch

/**
 * Takes a photo with the app's own camera, so no other app keeps a copy, after asking for the camera where that is
 * needed. The person looks at the photo first; [onPhoto] gets it once they want to use it: a JPEG that says nothing
 * but which way up it is, kept in memory only, its longer side at most [maxPixels] px.
 *
 * [front] is the camera to begin with; the person can change it. Needs a limited height. [otherWay] as in
 * [io.github.obhijatra.app.capture.code.CodeScanner].
 */
@Composable
fun PhotoCamera(
    onPhoto: (CapturedFile) -> Unit,
    modifier: Modifier = Modifier,
    maxPixels: Int? = PictureWish.USUAL_LONGEST_SIDE,
    front: Boolean = false,
    otherWay: @Composable () -> Unit = {}
) {
    PermissionGate(PermissionReason.TakePhoto, modifier, otherWay) {
        val capture = remember(maxPixels) { captureOf(maxPixels) }
        val camera = remember { CameraOnScreen() }
        FollowTheHand(LocalContext.current, capture)
        TakingPhoto(
            maxPixels = maxPixels,
            ready = camera.phase == CameraPhase.On,
            shoot = { capture.takePicture().toRawPhoto() },
            onPhoto = onPhoto
        ) { LiveCamera(capture, camera, Modifier.weight(1f).fillMaxWidth(), front) }
    }
}

/** The way from the camera to a photo the person is content with. */
@Composable
internal fun TakingPhoto(
    maxPixels: Int?,
    ready: Boolean,
    shoot: suspend () -> RawPhoto,
    onPhoto: (CapturedFile) -> Unit,
    camera: @Composable ColumnScope.() -> Unit
) {
    // A photo that was just taken survives turning the phone.
    val taking = retain(maxPixels) { PhotoTaking(maxPixels) }
    val scope = rememberCoroutineScope()
    val look = LocalCaptureLook.current
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        when (val step = taking.step) {
            is PhotoStep.Looking -> LookingAtPhoto(step, taking::again) { onPhoto(step.photo) }

            PhotoStep.Aiming, PhotoStep.Developing -> {
                camera()
                if (taking.failed) look.notice(stringResource(R.string.fill_photo_failed), Modifier)
                val busy = step == PhotoStep.Developing
                look.mainButton(
                    stringResource(if (busy) R.string.common_working else R.string.fill_photo_take),
                    { scope.launch { taking.take(shoot) } },
                    Modifier.fillMaxWidth(),
                    ready && !busy
                )
            }
        }
    }
}

@Composable
private fun ColumnScope.LookingAtPhoto(step: PhotoStep.Looking, onAgain: () -> Unit, onUse: () -> Unit) {
    val look = LocalCaptureLook.current
    // Going back from here means the camera, not leaving with the photo lost.
    BackHandler(onBack = onAgain)
    Image(
        step.picture.asImageBitmap(),
        stringResource(R.string.fill_photo_given),
        Modifier.weight(1f).fillMaxWidth()
    )
    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        look.otherButton(stringResource(R.string.fill_photo_again), onAgain, Modifier.weight(1f))
        look.mainButton(stringResource(R.string.android_capture_photo_use), onUse, Modifier.weight(1f), true)
    }
}

/** Most people lock the screen upright, so only the phone itself knows that it is held sideways for a photo. */
@Composable
private fun FollowTheHand(context: Context, capture: ImageCapture) {
    DisposableEffect(context, capture) {
        val listener = object : OrientationEventListener(context) {
            override fun onOrientationChanged(degrees: Int) {
                rotationFor(degrees)?.let { capture.targetRotation = it }
            }
        }
        if (listener.canDetectOrientation()) listener.enable()
        onDispose(listener::disable)
    }
}

/** How the screen would be turned for a phone held at [degrees]; null while it lies flat. */
internal fun rotationFor(degrees: Int): Int? = when (degrees) {
    OrientationEventListener.ORIENTATION_UNKNOWN -> null

    // The phone turns one way, what is on its screen the other.
    in 45 until 135 -> Surface.ROTATION_270

    in 135 until 225 -> Surface.ROTATION_180

    in 225 until 315 -> Surface.ROTATION_90

    else -> Surface.ROTATION_0
}

/** The camera itself makes the photo about as large as it is needed: less memory and less time than shrinking. */
private fun captureOf(maxPixels: Int?): ImageCapture {
    val side = maxPixels ?: LARGEST
    val size = ResolutionStrategy(
        Size(side, side * 3 / 4),
        ResolutionStrategy.FALLBACK_RULE_CLOSEST_HIGHER_THEN_LOWER
    )
    return ImageCapture.Builder()
        .setResolutionSelector(ResolutionSelector.Builder().setResolutionStrategy(size).build())
        .setJpegQuality(JPEG_QUALITY)
        .build()
}

/** 12 megapixels, in px of the longer side. More shows the noise of a small lens, not more of the world. */
private const val LARGEST = 4000
