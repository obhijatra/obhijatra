// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.graphics.ImageDecoder
import android.util.LruCache
import androidx.compose.runtime.Composable
import androidx.compose.runtime.produceState
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FileOrigin
import java.io.IOException
import java.io.InputStream
import java.nio.ByteBuffer
import kotlin.math.max
import kotlin.math.roundToInt
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** What there is to look at and to listen to. */
internal class Gallery(files: RecordFiles, scope: CoroutineScope) {
    val pictures = Pictures(files)
    val sounds = Sounds(files, scope)
}

/** Pictures of the form and of the record, made as small as they are shown and kept for as long as there is room. */
internal class Pictures(private val files: RecordFiles) {
    private val cache = object : LruCache<String, ImageBitmap>(MOST) {
        override fun sizeOf(key: String, value: ImageBitmap) = value.width * value.height * BYTES
    }

    fun known(key: String): ImageBitmap? = cache[key]

    /** They are read again when they are shown the next time. */
    fun forget() = cache.evictAll()

    /** Null when it is missing, cannot be read now or is no picture. */
    suspend fun ofForm(name: String, side: Int): ImageBitmap? = load(keyOf(name, side), side) { files.formFile(name) }

    suspend fun ofRecord(file: AnswerFile, side: Int): ImageBitmap? {
        if (file.origin == FileOrigin.FORM) return ofForm(file.name, side)
        return load(keyOf(file, side), side) { files.openFile(file) }
    }

    private suspend fun load(key: String, side: Int, open: suspend () -> InputStream?): ImageBitmap? {
        cache[key]?.let { return it }
        val picture = withContext(Dispatchers.IO) {
            try {
                open()?.use { decode(it.readBytes(), side) }
            } catch (_: IOException) {
                null
            }
        } ?: return null
        cache.put(key, picture)
        return picture
    }

    companion object {
        private const val MOST = 24 * 1024 * 1024
        private const val BYTES = 4

        fun keyOf(name: String, side: Int) = "form/$side/$name"

        fun keyOf(file: AnswerFile, side: Int) = if (file.origin == FileOrigin.FORM) {
            keyOf(file.name, side)
        } else {
            "record/$side/${file.name}"
        }

        /** @throws IOException when these bytes are no picture. */
        fun decode(bytes: ByteArray, side: Int): ImageBitmap =
            ImageDecoder.decodeBitmap(ImageDecoder.createSource(ByteBuffer.wrap(bytes))) { decoder, info, _ ->
                val longest = max(info.size.width, info.size.height)
                if (longest > side) {
                    val share = side.toFloat() / longest
                    decoder.setTargetSize(
                        max(1, (info.size.width * share).roundToInt()),
                        max(1, (info.size.height * share).roundToInt())
                    )
                }
                decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
            }.asImageBitmap()
    }
}

internal sealed interface Shown {
    data object Loading : Shown

    data object Missing : Shown

    data class Ready(val picture: ImageBitmap) : Shown
}

@Composable
internal fun pictureOfForm(pictures: Pictures, name: String, side: Int): Shown {
    val known = pictures.known(Pictures.keyOf(name, side))
    return produceState(known?.let(Shown::Ready) ?: Shown.Loading, name, side) {
        value = pictures.ofForm(name, side)?.let(Shown::Ready) ?: Shown.Missing
    }.value
}

@Composable
internal fun pictureOfRecord(pictures: Pictures, file: AnswerFile, side: Int): Shown {
    val known = pictures.known(Pictures.keyOf(file, side))
    return produceState(known?.let(Shown::Ready) ?: Shown.Loading, file, side) {
        value = pictures.ofRecord(file, side)?.let(Shown::Ready) ?: Shown.Missing
    }.value
}
