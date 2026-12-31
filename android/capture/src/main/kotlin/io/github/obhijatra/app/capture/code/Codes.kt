// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.code

import android.graphics.Bitmap
import androidx.camera.core.ImageProxy
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.ifItFits
import io.github.obhijatra.app.capture.picture.PictureInMemory
import io.github.obhijatra.app.capture.picture.unpack
import java.io.IOException
import java.io.InputStream
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** The kinds of code that can be read, the same as in the web app. */
enum class CodeKind {
    Qr,
    Aztec,
    DataMatrix,
    Pdf417,
    Code128,
    Code39,
    Code93,
    Codabar,
    Ean13,
    Ean8,
    Itf,
    UpcA,
    UpcE
}

data class ScannedCode(val text: String, val kind: CodeKind)

/** A code in a picture, and how far its middle is from the middle of the picture, in px. */
internal class SeenCode(val code: ScannedCode, val offCentre: Float)

/** Finds codes in what the camera sees or in a picture. Used by one thread at a time. */
internal interface CodeReader {
    fun read(frame: ImageProxy): List<SeenCode>

    fun read(picture: Bitmap): List<SeenCode>
}

/** With several labels side by side, the person means the one they point at. */
internal fun List<SeenCode>.pointedAt(): ScannedCode? = minByOrNull { it.offCentre }?.code

/**
 * The code in a photo that was chosen, for a phone whose camera cannot be used; null when there is none in it.
 * Throws IOException when the photo cannot be read.
 */
suspend fun codeInPicture(photo: CapturedFile, kinds: Set<CodeKind> = CodeKind.entries.toSet()): ScannedCode? =
    codeInPicture(photo) { ZxingReader(kinds) }

internal suspend fun codeInPicture(photo: CapturedFile, newReader: () -> CodeReader): ScannedCode? =
    withContext(Dispatchers.IO) {
        val bytes = ifItFits { photo.open().use(InputStream::readBytes) }
        val picture = unpack(PictureInMemory(bytes).decoder(), PICTURE_SIDE)
        try {
            newReader().read(picture).pointedAt()
        } catch (e: LinkageError) {
            throw IOException("codes cannot be read on this phone", e)
        } finally {
            picture.recycle()
        }
    }

/** Fine enough for a code that fills a tenth of a photo. */
private const val PICTURE_SIDE = 2048
