// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.picture

import android.graphics.Bitmap
import android.graphics.Color
import android.media.ExifInterface
import android.util.Size
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.Samples
import java.io.IOException
import java.io.InputStream
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class PicturesTest {
    private fun clean(bytes: ByteArray, wish: PictureWish = PictureWish(null), name: String? = null): CapturedFile =
        runBlocking { cleanPicture(PictureInMemory(bytes), wish, name) }

    private fun CapturedFile.bytes() = open().use(InputStream::readBytes)

    private fun assertTellsNothing(file: CapturedFile) {
        val exif = Samples.exif(file)
        Samples.TELLING.keys.forEach { assertNull(it, exif.getAttribute(it)) }
    }

    @Test
    fun aPhotoThatIsSmallEnoughLosesOnlyWhatIsHidden() {
        val photo = Samples.telling(Samples.packed(640, 480), ExifInterface.ORIENTATION_ROTATE_90)
        assertEquals("2026:12:26 09:15:00", ExifInterface(photo.inputStream()).getAttribute("DateTimeOriginal"))

        val file = clean(photo, PictureWish(640))

        assertTellsNothing(file)
        assertEquals(6, Samples.exif(file).getAttributeInt(ExifInterface.TAG_ORIENTATION, 0))
        assertEquals("image/jpeg", file.type)
        assertEquals(file.bytes().size.toLong(), file.size)
        assertTrue(Samples.decoded(file).sameAs(Samples.bitmapOf(photo)))
    }

    @Test
    fun whatStandsBehindThePictureIsLeftOut() {
        val photo = Samples.packed(320, 240)
        val file = clean(photo + "a short film with its own place and time".toByteArray())
        assertArrayEquals(clean(photo).bytes(), file.bytes())
    }

    @Test
    fun aLargePhotoIsMadeSmallerAndUpright() {
        // Turned a quarter to the left in the file, as a phone held upright writes it.
        val lying = listOf(Color.GREEN, Color.YELLOW, Color.RED, Color.BLUE)
        val photo = Samples.telling(
            Samples.packed(3000, 2000, colours = lying),
            ExifInterface.ORIENTATION_ROTATE_90
        )

        val file = clean(photo, PictureWish(1280), "IMG_1.jpeg")

        val picture = Samples.decoded(file)
        assertEquals(853 to 1280, picture.width to picture.height)
        assertEquals(Samples.COLOURS, Samples.fields(picture))
        assertTellsNothing(file)
        assertEquals(0, Samples.exif(file).getAttributeInt(ExifInterface.TAG_ORIENTATION, 0))
        assertEquals("IMG_1.jpg", file.name)
        assertEquals(file.bytes().size.toLong(), file.size)
    }

    @Test
    fun aFormCanAskToKeepThePlace() {
        val photo = Samples.telling(Samples.packed(1600, 1200), ExifInterface.ORIENTATION_ROTATE_180)

        assertArrayEquals(photo, clean(photo, PictureWish(null, keepPlace = true)).bytes())

        val exif = Samples.exif(clean(photo, PictureWish(800, keepPlace = true)))
        Samples.TELLING.forEach { (tag, value) -> assertEquals(value, exif.getAttribute(tag)) }
        assertEquals(1, exif.getAttributeInt(ExifInterface.TAG_ORIENTATION, 0))
    }

    @Test
    fun aPngStaysOneAndLosesItsNotes() {
        val png = Samples.packed(200, 100, Bitmap.CompressFormat.PNG)
        val note = "tEXt".toByteArray() + "Author\u0000made up".toByteArray()
        val chunk = byteArrayOf(0, 0, 0, (note.size - 4).toByte()) + note + ByteArray(4)
        // The first block of a PNG, IHDR, ends at byte 33.
        val telling = png.copyOf(33) + chunk + png.copyOfRange(33, png.size)

        val file = clean(telling)

        assertEquals("image/png", file.type)
        assertArrayEquals(clean(png).bytes(), file.bytes())
        assertFalse("Author" in file.bytes().toString(Charsets.ISO_8859_1))
        assertEquals(Samples.COLOURS, Samples.fields(Samples.decoded(file)))
    }

    @Test
    fun aLargePngIsMadeSmallerAndStaysSeeThrough() {
        val png = Samples.packed(800, 400, Bitmap.CompressFormat.PNG, listOf(Color.RED, 0, 0, Color.BLUE))
        val file = clean(png, PictureWish(400))
        val picture = Samples.decoded(file)
        assertEquals("image/png", file.type)
        assertEquals(400 to 200, picture.width to picture.height)
        assertEquals(0, Color.alpha(picture.getPixel(300, 50)))
    }

    @Test
    fun anyOtherKindBecomesAJpegOnWhiteGround() {
        val webp = Samples.packed(
            300,
            200,
            Bitmap.CompressFormat.WEBP_LOSSLESS,
            listOf(Color.RED, 0, 0, Color.BLUE)
        )
        val file = clean(webp, name = "picture.webp")
        assertEquals("image/jpeg", file.type)
        assertEquals("picture.jpg", file.name)
        val fields = Samples.fields(Samples.decoded(file))
        assertEquals(listOf(Color.RED, Color.WHITE, Color.WHITE, Color.BLUE), fields)
    }

    @Test
    fun whatIsNoPictureIsRefused() {
        val photo = Samples.packed(320, 240)
        val png = Samples.packed(320, 240, Bitmap.CompressFormat.PNG)
        listOf(
            "not a picture".toByteArray(),
            ByteArray(0),
            photo.copyOf(100),
            png.copyOf(png.size / 2)
        ).forEach { assertThrows(UnknownPicture::class.java) { clean(it) } }
    }

    @Test
    fun aFaultWhileReadingIsNotTakenForABadPicture() {
        val broken = object : PictureSource {
            override fun open() = throw IOException("no connection")

            override fun decoder() = throw IOException("no connection")
        }
        val fault = assertThrows(IOException::class.java) { runBlocking { cleanPicture(broken, PictureWish()) } }
        assertFalse(fault is UnknownPicture)
    }

    @Test
    fun evenAHugePhotoIsUnpackedWithinTheLimit() {
        assertEquals(Size(1280, 960), sizeToDraw(Size(4000, 3000), 1280))
        assertEquals(Size(1000, 750), sizeToDraw(Size(1000, 750), 1280))
        assertEquals(Size(4080, 3060), sizeToDraw(Size(4080, 3060), Int.MAX_VALUE))
        // 108 megapixels, as large as wished: a third of each side.
        assertEquals(Size(4000, 3000), sizeToDraw(Size(12000, 9000), Int.MAX_VALUE))
        assertEquals(Size(4000, 3000), sizeToDraw(Size(8000, 6000), 6000))
        assertEquals(Size(1280, 1), sizeToDraw(Size(100_000, 10), 1280))
    }
}
