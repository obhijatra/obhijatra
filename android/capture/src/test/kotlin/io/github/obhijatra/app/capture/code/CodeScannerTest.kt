// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.code

import android.graphics.Bitmap
import androidx.camera.core.ImageProxy
import androidx.compose.material3.Text
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.EncodeHintType
import com.google.zxing.NotFoundException
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import com.google.zxing.qrcode.QRCodeWriter
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.FileInMemory
import io.github.obhijatra.app.capture.Samples
import io.github.obhijatra.app.capture.TooLargeHere
import io.github.obhijatra.app.capture.show
import io.github.obhijatra.app.capture.words
import io.github.obhijatra.app.core.strings.R
import java.io.ByteArrayOutputStream
import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class CodeScannerTest {
    @get:Rule
    val compose = createComposeRule()

    /** zxing-cpp has no version for a PC, so its forerunner in Java reads here. */
    private object JavaReader : CodeReader {
        override fun read(frame: ImageProxy) = error("only pictures")

        override fun read(picture: Bitmap): List<SeenCode> {
            val pixels = IntArray(picture.width * picture.height)
            picture.getPixels(pixels, 0, picture.width, 0, 0, picture.width, picture.height)
            val light = RGBLuminanceSource(picture.width, picture.height, pixels)
            return try {
                val text = QRCodeReader().decode(BinaryBitmap(HybridBinarizer(light))).text
                listOf(SeenCode(ScannedCode(text, CodeKind.Qr), 0f))
            } catch (_: NotFoundException) {
                emptyList()
            }
        }
    }

    private fun picture(bytes: ByteArray) = FileInMemory(bytes, "image/png")

    private val inUtf8 = mapOf(EncodeHintType.CHARACTER_SET to "UTF-8")

    private fun drawn(text: String): ByteArray {
        val code = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, 300, 300, inUtf8)
        val bitmap = Bitmap.createBitmap(300, 300, Bitmap.Config.ARGB_8888)
        for (x in 0 until 300) for (y in 0 until 300) bitmap.setPixel(x, y, if (code[x, y]) -0x1000000 else -1)
        return ByteArrayOutputStream().also { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
    }

    @Test
    fun aCodeThatWasSeenIsPassedOn() {
        val watcher = CodeWatcher({ JavaReader }, { 0 })
        val codes = mutableListOf<ScannedCode>()
        compose.show { Scanning(watcher, codes::add) { Text("The camera") } }
        compose.onNodeWithText("The camera").assertIsDisplayed()
        compose.words(R.string.fill_scan_hint).assertIsDisplayed()

        val code = ScannedCode("HH-0101", CodeKind.Code128)
        watcher.sightings.trySend(Sighting.Read(code))
        compose.waitForIdle()
        assertEquals(listOf(code), codes)
    }

    @Test
    fun aPhoneThatCannotReadCodesSendsThePersonToTyping() {
        val watcher = CodeWatcher({ JavaReader }, { 0 })
        compose.show { Scanning(watcher, {}) { Text("The camera") } }
        watcher.sightings.trySend(Sighting.Impossible)
        compose.words(R.string.fill_scanner_failed).assertIsDisplayed()
        compose.onNodeWithText("The camera").assertDoesNotExist()
    }

    @Test
    fun aPhotoOfACodeDoesAsWell() = runBlocking {
        val found = codeInPicture(picture(drawn("জরিপ HH-0101"))) { JavaReader }
        assertEquals(ScannedCode("জরিপ HH-0101", CodeKind.Qr), found)
        assertNull(codeInPicture(picture(Samples.packed(200, 200))) { JavaReader })
    }

    @Test
    fun faultsWithAPhotoOfACodeAreOneKindOfException() {
        assertThrows(IOException::class.java) {
            runBlocking { codeInPicture(picture("no picture".toByteArray())) { JavaReader } }
        }
        assertThrows(IOException::class.java) {
            runBlocking { codeInPicture(picture(Samples.packed(9, 9))) { throw UnsatisfiedLinkError() } }
        }
        val huge = object : CapturedFile by picture(ByteArray(0)) {
            override fun open() = throw OutOfMemoryError()
        }
        assertThrows(TooLargeHere::class.java) { runBlocking { codeInPicture(huge) { JavaReader } } }
    }
}
