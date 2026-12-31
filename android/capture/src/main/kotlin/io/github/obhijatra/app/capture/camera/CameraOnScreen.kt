// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.camera

import android.content.Context
import androidx.camera.core.Camera
import androidx.camera.core.CameraSelector
import androidx.camera.core.CameraState
import androidx.camera.core.FocusMeteringAction
import androidx.camera.core.Preview
import androidx.camera.core.SurfaceOrientedMeteringPointFactory
import androidx.camera.core.SurfaceRequest
import androidx.camera.core.TorchState
import androidx.camera.core.UseCase
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.lifecycle.awaitInstance
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.Observer
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.withContext

internal enum class CameraPhase {
    Opening,
    On,

    /** The phone has none, another app keeps it, or an administrator switched it off. */
    None
}

/** What the screen needs to know about the camera. */
internal interface CameraStatus {
    val phase: CameraPhase

    /** Whether the light is on; null for a camera without one. */
    val light: Boolean?

    /** Whether the phone has a camera on its other side too. */
    val hasOther: Boolean

    fun light(on: Boolean)
}

/** One camera of the phone, joined to a screen. All of it happens on the main thread, as CameraX wants it. */
@Stable
internal class CameraOnScreen : CameraStatus {
    private var usable by mutableStateOf(true)
    private var streaming by mutableStateOf(false)
    override val phase
        get() = when {
            !usable -> CameraPhase.None
            streaming -> CameraPhase.On
            else -> CameraPhase.Opening
        }
    override var light by mutableStateOf<Boolean?>(null)
        private set
    override var hasOther by mutableStateOf(false)
        private set

    /** Where CameraX wants its picture drawn. */
    var request by mutableStateOf<SurfaceRequest?>(null)
        private set

    private var camera: Camera? = null

    /** Keeps the camera on until the coroutine is cancelled; CameraX itself switches it off while the app is away. */
    suspend fun show(context: Context, owner: LifecycleOwner, front: Boolean, use: UseCase, near: Boolean) {
        usable = true
        val preview = Preview.Builder().build().apply { setSurfaceProvider { request = it } }
        var provider: ProcessCameraProvider? = null
        try {
            provider = ProcessCameraProvider.awaitInstance(context)
            val sides = SIDES.filter(provider::hasCamera)
            hasOther = sides.size > 1
            val wanted = if (front) CameraSelector.DEFAULT_FRONT_CAMERA else CameraSelector.DEFAULT_BACK_CAMERA
            val side = wanted.takeIf { it in sides } ?: sides.firstOrNull()
            usable = side != null
            if (side == null) return
            follow(provider.bindToLifecycle(owner, side, preview, use), owner, near)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // CameraX has many ways to say that this phone's camera cannot be used now, all with the same meaning here.
            usable = false
        } finally {
            // In tests on a phone a coroutine that is cancelled can end on another thread than it began on.
            withContext(NonCancellable + Dispatchers.Main.immediate) { provider?.unbind(preview, use) }
            camera = null
            light = null
            request = null
            streaming = false
        }
    }

    private suspend fun follow(camera: Camera, owner: LifecycleOwner, near: Boolean): Nothing {
        this.camera = camera
        val info = camera.cameraInfo
        val lit = Observer<Int> { light = if (info.hasFlashUnit()) it == TorchState.ON else null }
        // CameraX goes on trying when another app has the camera, so this can change back.
        val state = Observer<CameraState> { usable = it.error == null }
        if (near && !camera.canFocus()) {
            camera.cameraControl.setZoomRatio(zoomForNear(info.zoomState.value?.maxZoomRatio ?: 1f))
        }
        info.torchState.observe(owner, lit)
        info.cameraState.observe(owner, state)
        try {
            awaitCancellation()
        } finally {
            info.torchState.removeObserver(lit)
            info.cameraState.removeObserver(state)
        }
    }

    fun streams(state: Int) {
        streaming = state == Preview.STREAM_STATE_STREAMING
    }

    override fun light(on: Boolean) {
        camera?.cameraControl?.enableTorch(on)
    }

    private companion object {
        val SIDES = listOf(CameraSelector.DEFAULT_BACK_CAMERA, CameraSelector.DEFAULT_FRONT_CAMERA)
    }
}

private fun Camera.canFocus(): Boolean {
    val middle = SurfaceOrientedMeteringPointFactory(1f, 1f).createPoint(0.5f, 0.5f)
    return cameraInfo.isFocusMeteringSupported(
        FocusMeteringAction.Builder(middle, FocusMeteringAction.FLAG_AF).build()
    )
}

/** A lens without focus is sharp from about half a metre; from there a code needs to look twice as large. */
internal fun zoomForNear(most: Float): Float = most.coerceIn(1f, 2f)
