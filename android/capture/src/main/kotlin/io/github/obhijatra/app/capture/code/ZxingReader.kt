// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.code

import android.graphics.Bitmap
import androidx.camera.core.ImageProxy
import kotlin.math.hypot
import zxingcpp.BarcodeReader
import zxingcpp.BarcodeReader.Format

/** zxing-cpp's reader. Making one loads its native library, which exists for phones only. */
internal class ZxingReader(kinds: Set<CodeKind>) : CodeReader {
    private val reader = BarcodeReader(
        BarcodeReader.Options(
            formats = FORMATS.filterKeys(kinds::contains).values.toSet(),
            // Labels in the field are worn, small, upside down and sometimes white on black.
            tryHarder = true,
            tryRotate = true,
            tryInvert = true,
            tryDownscale = true,
            maxNumberOfSymbols = 8,
            textMode = BarcodeReader.TextMode.PLAIN
        )
    )

    override fun read(frame: ImageProxy): List<SeenCode> {
        val turned = frame.imageInfo.rotationDegrees % 180 != 0
        val (width, height) = frame.cropRect.run { if (turned) height() to width() else width() to height() }
        return reader.read(frame).mapNotNull { it.seen(width, height) }
    }

    override fun read(picture: Bitmap): List<SeenCode> =
        reader.read(picture).mapNotNull { it.seen(picture.width, picture.height) }

    private fun BarcodeReader.Result.seen(width: Int, height: Int): SeenCode? {
        val kind = kindOf(format) ?: return null
        val text = text?.takeIf(String::isNotBlank) ?: return null
        val corners = position.run { listOf(topLeft, topRight, bottomRight, bottomLeft) }
        val x = corners.sumOf { it.x } / 4f - width / 2f
        val y = corners.sumOf { it.y } / 4f - height / 2f
        return SeenCode(ScannedCode(text, kind), hypot(x, y))
    }

    companion object {
        private val FORMATS = mapOf(
            CodeKind.Qr to Format.QR_CODE,
            CodeKind.Aztec to Format.AZTEC,
            CodeKind.DataMatrix to Format.DATA_MATRIX,
            CodeKind.Pdf417 to Format.PDF_417,
            CodeKind.Code128 to Format.CODE_128,
            CodeKind.Code39 to Format.CODE_39,
            CodeKind.Code93 to Format.CODE_93,
            CodeKind.Codabar to Format.CODABAR,
            CodeKind.Ean13 to Format.EAN_13,
            CodeKind.Ean8 to Format.EAN_8,
            CodeKind.Itf to Format.ITF,
            CodeKind.UpcA to Format.UPC_A,
            CodeKind.UpcE to Format.UPC_E
        )

        /** The reader names the variety it saw, such as model 2 of the QR code; its last byte is the family. */
        fun kindOf(format: Format): CodeKind? = FORMATS.entries.find { it.value == format }?.key
            ?: FORMATS.entries.find { it.value.value and 0xff == format.value and 0xff }?.key
    }
}
