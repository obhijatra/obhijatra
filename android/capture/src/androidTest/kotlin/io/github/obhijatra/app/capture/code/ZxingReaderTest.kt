// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.code

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ImageFormat
import android.graphics.Rect
import androidx.camera.core.ImageInfo
import androidx.camera.core.ImageProxy
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.MultiFormatWriter
import java.lang.reflect.Proxy
import java.nio.ByteBuffer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/** The real reader, which runs only on a phone or an emulator, with codes that another library has drawn. */
@RunWith(AndroidJUnit4::class)
class ZxingReaderTest {
    private val reader = ZxingReader(CodeKind.entries.toSet())

    private fun drawn(text: String, format: BarcodeFormat, width: Int = 300, height: Int = 300): Bitmap {
        val hints = mapOf(EncodeHintType.CHARACTER_SET to "UTF-8")
        val code = MultiFormatWriter().encode(text, format, width, height, hints)
        // Not every kind keeps to the size it is given.
        val (across, down) = code.width to code.height
        val pixels = IntArray(across * down) { if (code[it % across, it / across]) Color.BLACK else Color.WHITE }
        return Bitmap.createBitmap(pixels, across, down, Bitmap.Config.ARGB_8888)
    }

    private fun onPaper(width: Int, height: Int, vararg codes: Pair<Bitmap, Pair<Float, Float>>): Bitmap {
        val paper = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(paper).apply { drawColor(Color.WHITE) }
        codes.forEach { (code, at) -> canvas.drawBitmap(code, at.first, at.second, null) }
        return paper
    }

    /** The picture as the camera gives it: its brightness, with a gap behind every row. */
    private fun frame(picture: Bitmap, turn: Int): ImageProxy {
        val stride = picture.width + 32
        val light = ByteBuffer.allocateDirect(stride * picture.height)
        for (y in 0 until picture.height) {
            for (x in 0 until picture.width) light.put(y * stride + x, Color.red(picture.getPixel(x, y)).toByte())
        }
        val plane = stand<ImageProxy.PlaneProxy>("getBuffer" to light, "getRowStride" to stride, "getPixelStride" to 1)
        return Frame(Rect(0, 0, picture.width, picture.height), stand("getRotationDegrees" to turn), plane)
    }

    /** Written out, because Android 10 cannot stand in for an interface that names a class of a later Android. */
    private class Frame(private val size: Rect, private val info: ImageInfo, private val plane: ImageProxy.PlaneProxy) :
        ImageProxy {
        override val format = ImageFormat.YUV_420_888
        override val width = size.width()
        override val height = size.height()
        override val cropRect = size

        override fun setCropRect(rect: Rect?) = error("not asked for")

        override fun getPlanes() = arrayOf(plane)

        override fun getImageInfo() = info

        override fun getImage() = null

        override fun close() = Unit
    }

    private inline fun <reified T> stand(vararg answers: Pair<String, Any>): T {
        val known = answers.toMap()
        return Proxy.newProxyInstance(T::class.java.classLoader, arrayOf(T::class.java)) { _, method, _ ->
            known.getValue(method.name)
        } as T
    }

    @Test
    fun aQrCodeIsReadFromAPicture() {
        val seen = reader.read(drawn("জরিপ HH-0101", BarcodeFormat.QR_CODE))
        assertEquals(ScannedCode("জরিপ HH-0101", CodeKind.Qr), seen.pointedAt())
        assertTrue(reader.read(onPaper(200, 200)).isEmpty())
    }

    @Test
    fun aCodeIsReadHoweverThePhoneIsHeld() {
        val paper = onPaper(1280, 960, drawn("HH-0101", BarcodeFormat.QR_CODE) to (490f to 330f))
        listOf(0, 90, 180, 270).forEach { turn ->
            assertEquals("turned by $turn", "HH-0101", reader.read(frame(paper, turn)).pointedAt()?.text)
        }
    }

    @Test
    fun theCodeInTheMiddleOfThePictureCounts() {
        val paper = onPaper(
            1280,
            960,
            drawn("corner", BarcodeFormat.QR_CODE) to (0f to 0f),
            drawn("middle", BarcodeFormat.QR_CODE) to (520f to 340f),
            drawn("edge", BarcodeFormat.QR_CODE) to (970f to 640f)
        )
        listOf(0, 90, 180, 270).forEach { turn ->
            val seen = reader.read(frame(paper, turn))
            assertEquals("turned by $turn", 3, seen.size)
            assertEquals("turned by $turn", "middle", seen.pointedAt()?.text)
        }
    }

    @Test
    fun everyKindIsReadAndNamed() {
        mapOf(
            CodeKind.Qr to (BarcodeFormat.QR_CODE to "HH-0101"),
            CodeKind.Aztec to (BarcodeFormat.AZTEC to "HH-0101"),
            CodeKind.DataMatrix to (BarcodeFormat.DATA_MATRIX to "HH-0101"),
            CodeKind.Pdf417 to (BarcodeFormat.PDF_417 to "HH-0101"),
            CodeKind.Code128 to (BarcodeFormat.CODE_128 to "HH-0101"),
            CodeKind.Code39 to (BarcodeFormat.CODE_39 to "HH-0101"),
            CodeKind.Code93 to (BarcodeFormat.CODE_93 to "HH-0101"),
            CodeKind.Ean13 to (BarcodeFormat.EAN_13 to "5901234123457"),
            CodeKind.Ean8 to (BarcodeFormat.EAN_8 to "96385074"),
            CodeKind.Itf to (BarcodeFormat.ITF to "30712345000010")
        ).forEach { (kind, drawing) ->
            val (format, text) = drawing
            val paper = onPaper(900, 500, drawn(text, format, 600, 300) to (150f to 100f))
            // With this kind alone, so that a code that could be two kinds is no riddle.
            assertEquals(ScannedCode(text, kind), ZxingReader(setOf(kind)).read(paper).pointedAt())
        }
    }

    @Test
    fun onlyTheKindsThatAreWantedAreRead() {
        val code = drawn("HH-0101", BarcodeFormat.CODE_128, 600, 200)
        assertTrue(ZxingReader(setOf(CodeKind.Qr)).read(code).isEmpty())
    }
}
