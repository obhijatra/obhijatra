// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.picture

import android.graphics.Bitmap
import android.graphics.BlendMode
import android.graphics.Color
import android.graphics.ColorSpace
import android.graphics.ImageDecoder
import android.graphics.PixelFormat
import android.os.Build
import android.util.Size
import io.github.obhijatra.app.capture.TooLargeHere
import java.io.ByteArrayOutputStream
import java.io.IOException
import kotlin.math.ceil
import kotlin.math.roundToInt
import kotlin.math.sqrt

/** How much detail a photo keeps when it is written anew; more makes files larger, not better to look at. */
internal const val JPEG_QUALITY = 80

/**
 * The most px that are ever unpacked at once: a photo of 12 megapixels, 50 MB. A phone with 2 GB has room for that,
 * and larger photos are read coarser in the first place.
 */
internal const val MOST_PIXELS = 12_800_000

/** Draws the picture anew, upright and no larger than wished, and packs it again. */
internal fun redraw(source: ImageDecoder.Source, maxPixels: Int?, asPng: Boolean): ByteArray {
    val picture = unpack(source, maxPixels ?: Int.MAX_VALUE, seeThrough = asPng)
    try {
        val out = ByteArrayOutputStream()
        val format = if (asPng) Bitmap.CompressFormat.PNG else Bitmap.CompressFormat.JPEG
        if (!picture.compress(format, JPEG_QUALITY, out)) throw IOException("the picture could not be packed")
        return out.toByteArray()
    } finally {
        picture.recycle()
    }
}

/** The picture in memory, upright, its longer side at most [longest] px and never more than [MOST_PIXELS]. */
internal fun unpack(source: ImageDecoder.Source, longest: Int, seeThrough: Boolean = false): Bitmap = try {
    ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
        val size = sizeToDraw(info.size, longest)
        if (size != info.size) decoder.setTargetSize(size.width, size.height)
        decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
        decoder.setTargetColorSpace(ColorSpace.get(ColorSpace.Named.SRGB))
        if (!seeThrough) {
            // JPEG has no "see-through": without a ground it would come out black.
            decoder.setPostProcessor { canvas ->
                canvas.drawColor(Color.WHITE, BlendMode.DST_OVER)
                PixelFormat.OPAQUE
            }
        }
    }.also {
        // The second picture for bright screens would be written into the file too.
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) it.gainmap = null
    }
} catch (e: ImageDecoder.DecodeException) {
    if (e.error == ImageDecoder.DecodeException.SOURCE_EXCEPTION) throw IOException(e)
    throw UnknownPicture(e)
} catch (e: OutOfMemoryError) {
    throw TooLargeHere(e)
}

/**
 * The size to draw a picture of [size] in. It is unpacked at a whole fraction of its size and then scaled down from
 * there, so for a very large one the fraction, and with it the most that is in memory, is fixed first.
 */
internal fun sizeToDraw(size: Size, longest: Int): Size {
    val all = size.width.toLong() * size.height
    val fraction = ceil(sqrt(all.toDouble() / MOST_PIXELS)).coerceAtLeast(1.0)
    val side = maxOf(size.width, size.height)
    val share = minOf(1 / fraction, longest.toDouble() / side)
    if (share >= 1) return size
    return Size(
        (size.width * share).roundToInt().coerceAtLeast(1),
        (size.height * share).roundToInt().coerceAtLeast(1)
    )
}
