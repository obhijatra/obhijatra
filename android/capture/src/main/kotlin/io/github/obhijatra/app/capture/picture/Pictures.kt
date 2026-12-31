// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.picture

import android.content.ContentResolver
import android.graphics.ImageDecoder
import android.net.Uri
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.FileInMemory
import io.github.obhijatra.app.capture.JPEG
import io.github.obhijatra.app.capture.PNG
import io.github.obhijatra.app.capture.ifItFits
import java.io.FileNotFoundException
import java.io.IOException
import java.io.InputStream
import java.nio.ByteBuffer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** What a photo has to become before it goes into a record. */
data class PictureWish(
    /** The most px the longer side may have (max-pixels of the form); null leaves the size as it is. */
    val maxPixels: Int? = USUAL_LONGEST_SIDE,
    /** The form asks for photos with the place they were taken at. */
    val keepPlace: Boolean = false
) {
    companion object {
        /** Enough to read a page of a register, and small enough for a weak connection. */
        const val USUAL_LONGEST_SIDE = 1280
    }
}

/** No way was found to read the picture, so its hidden data cannot be taken out either. */
class UnknownPicture(cause: Throwable? = null) : IOException("this phone cannot read this picture", cause)

/** Where a picture comes from. It is read more than once. */
internal interface PictureSource {
    fun open(): InputStream

    fun decoder(): ImageDecoder.Source
}

internal class PictureInMemory(private val bytes: ByteArray) : PictureSource {
    override fun open() = bytes.inputStream()

    override fun decoder() = ImageDecoder.createSource(ByteBuffer.wrap(bytes))
}

internal class PictureElsewhere(private val resolver: ContentResolver, private val uri: Uri) : PictureSource {
    override fun open(): InputStream = resolver.openInputStream(uri) ?: throw FileNotFoundException()

    override fun decoder() = ImageDecoder.createSource(resolver, uri)
}

/**
 * The picture without what its file says about where, when and on which phone it was taken, and made smaller where
 * that is wished. One that is small enough keeps every px: what is hidden is cut out while the file is read. Any
 * other is drawn anew, which leaves everything but the picture behind, whatever kind of file it was.
 *
 * Throws UnknownPicture for a file that is no picture this phone can read, TooLargeHere for one that its memory has no
 * room for, and IOException when reading fails.
 */
internal suspend fun cleanPicture(source: PictureSource, wish: PictureWish, name: String? = null): CapturedFile =
    withContext(Dispatchers.IO) { ifItFits { clean(source, wish, name) } }

private fun clean(source: PictureSource, wish: PictureWish, name: String?): CapturedFile {
    val jpeg = source.open().use(Jpeg::read)
    val side = if (jpeg != null) jpeg.longestSide else source.open().use(Png::longestSide) ?: 0
    val fits = side > 0 && side <= (wish.maxPixels ?: Int.MAX_VALUE)
    val open: () -> InputStream = when {
        wish.keepPlace -> source::open
        jpeg != null -> { -> Jpeg.cleaned(open = source::open) }
        else -> { -> Png(source.open()) }
    }
    val type = if (jpeg != null) JPEG else PNG
    val cleaned = if (fits) cleanedFile(name, type, open) else null
    return cleaned ?: drawnAnew(source, wish, name, isPng = jpeg == null && side > 0, jpeg?.exifForUpright())
}

/** Null when the file breaks off or makes no sense, which only reading it to its end can tell. */
private fun cleanedFile(name: String?, type: String, open: () -> InputStream): CapturedFile? = try {
    CleanedPicture(name, type, open().use(InputStream::count), open)
} catch (_: IOException) {
    null
}

private class CleanedPicture(
    override val name: String?,
    override val type: String,
    override val size: Long,
    private val opening: () -> InputStream
) : CapturedFile {
    override fun open() = opening()
}

private fun drawnAnew(
    source: PictureSource,
    wish: PictureWish,
    name: String?,
    isPng: Boolean,
    exif: ByteArray?
): CapturedFile {
    val drawn = redraw(source.decoder(), wish.maxPixels, isPng)
    if (isPng) return FileInMemory(drawn, PNG, name)
    val bytes = if (wish.keepPlace && exif != null) Jpeg.withExif(drawn, exif) else drawn
    return FileInMemory(bytes, JPEG, name?.let { it.substringBeforeLast('.') + ".jpg" })
}

private fun InputStream.count(): Long {
    val piece = ByteArray(64 * 1024)
    var all = 0L
    while (true) {
        val count = read(piece)
        if (count < 0) return all
        all += count
    }
}
