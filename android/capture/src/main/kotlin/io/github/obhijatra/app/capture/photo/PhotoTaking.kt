// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.photo

import android.graphics.Bitmap
import androidx.camera.core.ImageProxy
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.ifItFits
import io.github.obhijatra.app.capture.picture.Jpeg
import io.github.obhijatra.app.capture.picture.PictureInMemory
import io.github.obhijatra.app.capture.picture.PictureWish
import io.github.obhijatra.app.capture.picture.UnknownPicture
import io.github.obhijatra.app.capture.picture.cleanPicture
import io.github.obhijatra.app.capture.picture.unpack
import java.io.IOException
import java.io.InputStream
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/** A photo as the camera gives it: a JPEG, and how far it still has to be turned clockwise to stand upright. */
internal class RawPhoto(val jpeg: ByteArray, val turn: Int)

internal sealed interface PhotoStep {
    data object Aiming : PhotoStep

    data object Developing : PhotoStep

    /** The person looks at the photo and decides. */
    class Looking(val photo: CapturedFile, val picture: Bitmap) : PhotoStep
}

/**
 * From pressing the button to a photo that can go into a record. The cameras of some phones never answer; after
 * [patience] the person can press again.
 */
@Stable
internal class PhotoTaking(private val maxPixels: Int?, private val patience: Duration = 20.seconds) {
    var step by mutableStateOf<PhotoStep>(PhotoStep.Aiming)
        private set
    var failed by mutableStateOf(false)
        private set

    suspend fun take(shoot: suspend () -> RawPhoto) {
        if (step != PhotoStep.Aiming) return
        failed = false
        step = PhotoStep.Developing
        var next: PhotoStep = PhotoStep.Aiming
        try {
            next = ifItFits {
                develop(withTimeoutOrNull(patience) { shoot() } ?: throw IOException("the camera did not answer"))
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // Whatever went wrong, in the camera or in the picture, the answer to it is to try again.
            failed = true
        } finally {
            step = next
        }
    }

    fun again() {
        step = PhotoStep.Aiming
    }

    private suspend fun develop(raw: RawPhoto): PhotoStep = withContext(Dispatchers.IO) {
        val photo = cleanPicture(PictureInMemory(upright(raw)), PictureWish(maxPixels))
        val picture = unpack(PictureInMemory(photo.open().use(InputStream::readBytes)).decoder(), SCREEN)
        PhotoStep.Looking(photo, picture)
    }

    private companion object {
        /** The longer side of the photo to look at, in px: enough for the screens of cheap phones. */
        const val SCREEN = 1600
    }
}

/**
 * The photo without anything but the picture and which way up it is. Phones differ in whether they turn the picture
 * themselves or write into the file that it is turned; CameraX knows, so what the file says is replaced.
 */
@Throws(IOException::class)
internal fun upright(raw: RawPhoto): ByteArray {
    val orientation = when (raw.turn) {
        90 -> 6
        180 -> 3
        270 -> 8
        else -> 1
    }
    if (Jpeg.read(raw.jpeg.inputStream()) == null) throw UnknownPicture()
    return Jpeg.cleaned(orientation) { raw.jpeg.inputStream() }.use(InputStream::readBytes)
}

/** Takes the photo out of CameraX's hands; the memory it lies in is needed for the next one. */
internal fun ImageProxy.toRawPhoto(): RawPhoto = use {
    val buffer = planes[0].buffer.apply { rewind() }
    RawPhoto(ByteArray(buffer.remaining()).also(buffer::get), imageInfo.rotationDegrees)
}
