// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.photo

import android.graphics.Color
import android.media.ExifInterface
import android.view.OrientationEventListener.ORIENTATION_UNKNOWN
import android.view.Surface
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.Frame
import io.github.obhijatra.app.capture.Samples
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class PhotoTakingTest {
    /** The picture of a camera that lies on its side in the phone, as in most phones. */
    private val lying = listOf(Color.GREEN, Color.YELLOW, Color.RED, Color.BLUE)

    private fun taken(taking: PhotoTaking) = (taking.step as PhotoStep.Looking).photo

    @Test
    fun aPhotoStandsUprightAndTellsNothing() = runBlocking {
        val taking = PhotoTaking(600)
        val jpeg = Samples.telling(Samples.packed(1200, 800, colours = lying), ExifInterface.ORIENTATION_NORMAL)
        taking.take { RawPhoto(jpeg, 90) }

        val picture = Samples.decoded(taken(taking))
        assertEquals(400 to 600, picture.width to picture.height)
        assertEquals(Samples.COLOURS, Samples.fields(picture))
        Samples.TELLING.keys.forEach { assertNull(Samples.exif(taken(taking)).getAttribute(it)) }
        assertEquals(Samples.COLOURS, Samples.fields((taking.step as PhotoStep.Looking).picture))
    }

    @Test
    fun whatTheFileSaysAboutBeingTurnedIsReplaced() = runBlocking {
        // Small enough to be kept as it is. The file says one thing, CameraX, which knows the phone, another.
        val jpeg = Samples.telling(Samples.packed(300, 200, colours = lying), ExifInterface.ORIENTATION_ROTATE_270)
        mapOf(0 to 0, 90 to 6, 180 to 3, 270 to 8).forEach { (turn, orientation) ->
            val taking = PhotoTaking(600)
            taking.take { RawPhoto(jpeg, turn) }
            val exif = Samples.exif(taken(taking))
            assertEquals(orientation, exif.getAttributeInt(ExifInterface.TAG_ORIENTATION, 0))
        }
    }

    @Test
    fun whenItFailsThePersonCanTryAgain() = runBlocking {
        val taking = PhotoTaking(600)
        taking.take { error("the camera was taken away") }
        assertTrue(taking.failed)
        taking.take { RawPhoto("no picture".toByteArray(), 0) }
        assertTrue(taking.failed)
        taking.take { throw OutOfMemoryError() }
        assertTrue(taking.failed)
        assertEquals(PhotoStep.Aiming, taking.step)

        taking.take { RawPhoto(Samples.packed(60, 40), 0) }
        assertFalse(taking.failed)
        assertTrue(taking.step is PhotoStep.Looking)
        taking.again()
        assertEquals(PhotoStep.Aiming, taking.step)
    }

    @Test
    fun aCameraThatNeverAnswersCanBeAskedAgain() = runBlocking {
        val taking = PhotoTaking(600, patience = 50.milliseconds)
        taking.take { awaitCancellation() }
        assertTrue(taking.failed)
        assertEquals(PhotoStep.Aiming, taking.step)
    }

    @Test
    fun pressingTwiceTakesOnePhoto() = runBlocking {
        val taking = PhotoTaking(600)
        val shutter = CompletableDeferred<RawPhoto>()
        var shots = 0
        val first = launch { taking.take { shots++.let { shutter.await() } } }
        yield()
        assertEquals(PhotoStep.Developing, taking.step)
        taking.take { shots++.let { shutter.await() } }
        shutter.complete(RawPhoto(Samples.packed(60, 40), 0))
        first.join()
        assertEquals(1, shots)
    }

    @Test
    fun leavingWhileThePhotoIsMadeDoesNotLeaveTheScreenStuck() = runBlocking {
        val taking = PhotoTaking(600)
        val job = launch { taking.take { awaitCancellation() } }
        yield()
        job.cancelAndJoin()
        assertEquals(PhotoStep.Aiming, taking.step)
        assertFalse(taking.failed)
    }

    @Test
    fun theMemoryOfTheCameraIsGivenBack() {
        val frame = Frame(byteArrayOf(1, 2, 3), turn = 270)
        val raw = frame.proxy.toRawPhoto()
        assertArrayEquals(byteArrayOf(1, 2, 3), raw.jpeg)
        assertEquals(270, raw.turn)
        assertEquals(1, frame.closed)
    }

    @Test
    fun aPhoneHeldSidewaysTakesAPhotoThatIsNot() {
        val turns = listOf(0, 44, 45, 90, 134, 135, 180, 224, 225, 270, 314, 315, 359).map(::rotationFor)
        val expected = listOf(
            Surface.ROTATION_0, Surface.ROTATION_0,
            Surface.ROTATION_270, Surface.ROTATION_270, Surface.ROTATION_270,
            Surface.ROTATION_180, Surface.ROTATION_180, Surface.ROTATION_180,
            Surface.ROTATION_90, Surface.ROTATION_90, Surface.ROTATION_90,
            Surface.ROTATION_0, Surface.ROTATION_0
        )
        assertEquals(expected, turns)
        assertNull("lying flat", rotationFor(ORIENTATION_UNKNOWN))
    }
}
