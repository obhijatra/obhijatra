// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.media.ExifInterface
import java.io.ByteArrayOutputStream
import java.io.File
import kotlin.math.abs

/** Made-up photos: four fields of colour, so that a turned one can be told from an upright one. */
object Samples {
    /** Red and green above, blue and yellow below. */
    val COLOURS = listOf(Color.RED, Color.GREEN, Color.BLUE, Color.YELLOW)

    fun bitmap(width: Int, height: Int, colours: List<Int> = COLOURS): Bitmap {
        val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        colours.forEachIndexed { i, colour ->
            val left = if (i % 2 == 0) 0f else width / 2f
            val top = if (i < 2) 0f else height / 2f
            canvas.drawRect(left, top, left + width / 2f, top + height / 2f, Paint().apply { color = colour })
        }
        return bitmap
    }

    fun packed(
        width: Int,
        height: Int,
        format: Bitmap.CompressFormat = Bitmap.CompressFormat.JPEG,
        colours: List<Int> = COLOURS
    ): ByteArray =
        ByteArrayOutputStream().also { bitmap(width, height, colours).compress(format, 90, it) }.toByteArray()

    /** As a phone writes it: with the place, the time, the phone and the way it was held. */
    fun telling(jpeg: ByteArray, orientation: Int = ExifInterface.ORIENTATION_NORMAL): ByteArray {
        val file = File.createTempFile("photo", ".jpg")
        file.writeBytes(jpeg)
        ExifInterface(file.path).apply {
            TELLING.forEach(::setAttribute)
            setAttribute(ExifInterface.TAG_ORIENTATION, orientation.toString())
            saveAttributes()
        }
        return file.readBytes().also { file.delete() }
    }

    val TELLING = mapOf(
        ExifInterface.TAG_GPS_LATITUDE to "23/1,48/1,37/1",
        ExifInterface.TAG_GPS_LATITUDE_REF to "N",
        ExifInterface.TAG_GPS_LONGITUDE to "90/1,24/1,45/1",
        ExifInterface.TAG_GPS_LONGITUDE_REF to "E",
        ExifInterface.TAG_DATETIME_ORIGINAL to "2026:12:26 09:15:00",
        ExifInterface.TAG_MODEL to "Made-up phone"
    )

    fun exif(file: CapturedFile) = file.open().use { ExifInterface(it) }

    fun decoded(file: CapturedFile): Bitmap = file.open().use(BitmapFactory::decodeStream)

    fun bitmapOf(bytes: ByteArray): Bitmap = BitmapFactory.decodeByteArray(bytes, 0, bytes.size)

    /** The colours of the four fields, as [COLOURS] lists them. */
    fun fields(bitmap: Bitmap): List<Int> = listOf(1 to 1, 3 to 1, 1 to 3, 3 to 3).map { (x, y) ->
        nearest(bitmap.getPixel(bitmap.width * x / 4, bitmap.height * y / 4))
    }

    private fun nearest(colour: Int): Int = (COLOURS + Color.WHITE + Color.BLACK).minBy {
        abs(Color.red(it) - Color.red(colour)) + abs(Color.green(it) - Color.green(colour)) +
            abs(Color.blue(it) - Color.blue(colour))
    }
}
