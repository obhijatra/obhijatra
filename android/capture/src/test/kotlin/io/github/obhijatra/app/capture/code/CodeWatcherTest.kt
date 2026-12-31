// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.code

import android.graphics.Bitmap
import androidx.camera.core.ImageProxy
import io.github.obhijatra.app.capture.Frame
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import zxingcpp.BarcodeReader.Format

class CodeWatcherTest {
    private class FakeReader : CodeReader {
        var view: () -> List<SeenCode> = { emptyList() }
        var looks = 0

        override fun read(frame: ImageProxy): List<SeenCode> {
            looks++
            return view()
        }

        override fun read(picture: Bitmap) = view()
    }

    private val reader = FakeReader()
    private var now = 0L
    private val watcher = CodeWatcher({ reader }, { now })

    private fun see(vararg codes: SeenCode, after: Long = 200): Frame {
        now += after
        reader.view = { codes.toList() }
        return Frame().also { watcher.analyze(it.proxy) }
    }

    private fun code(text: String, offCentre: Float = 0f) = SeenCode(ScannedCode(text, CodeKind.Qr), offCentre)

    private fun told() = generateSequence { watcher.sightings.tryReceive().getOrNull() }
        .map { (it as? Sighting.Read)?.code?.text ?: "impossible" }.toList()

    @Test
    fun eachCodeIsToldOnceHoweverLongItStays() {
        repeat(3) { see(code("HH-0101")) }
        see()
        see(code("HH-0102"))
        see(code("HH-0101"))
        assertEquals(listOf("HH-0101", "HH-0102"), told())
    }

    @Test
    fun theCodeInTheMiddleCounts() {
        see(code("left", 300f), code("middle", 20f), code("right", 280f))
        assertEquals(listOf("middle"), told())
    }

    @Test
    fun everyPictureIsGivenBackAndNotEveryOneIsLookedAt() {
        val frames = List(10) { see(after = 30) }
        assertEquals(List(10) { 1 }, frames.map { it.closed })
        // At 30, 150 and 270 milliseconds.
        assertEquals(3, reader.looks)
    }

    @Test
    fun aPhoneThatCannotReadCodesSaysSoOnce() {
        now = 200
        reader.view = { throw UnsatisfiedLinkError("no library for this phone") }
        val frames = List(3) {
            now += 200
            Frame().also { watcher.analyze(it.proxy) }
        }
        assertEquals(List(3) { 1 }, frames.map { it.closed })
        assertEquals(listOf("impossible"), told())
        assertEquals(1, reader.looks)
    }

    @Test
    fun everyVarietyBelongsToItsKind() {
        mapOf(
            Format.QR_CODE to CodeKind.Qr,
            Format.QR_CODE_MODEL_2 to CodeKind.Qr,
            Format.AZTEC_CODE to CodeKind.Aztec,
            Format.DATA_MATRIX to CodeKind.DataMatrix,
            Format.COMPACT_PDF_417 to CodeKind.Pdf417,
            Format.CODE_128 to CodeKind.Code128,
            Format.CODE_39_STD to CodeKind.Code39,
            Format.CODE_93 to CodeKind.Code93,
            Format.CODABAR to CodeKind.Codabar,
            Format.EAN_13 to CodeKind.Ean13,
            Format.ISBN to CodeKind.Ean13,
            Format.EAN_8 to CodeKind.Ean8,
            Format.ITF_14 to CodeKind.Itf,
            Format.UPC_A to CodeKind.UpcA,
            Format.UPC_E to CodeKind.UpcE
        ).forEach { (format, kind) -> assertEquals(format.name, kind, ZxingReader.kindOf(format)) }
        assertNull(ZxingReader.kindOf(Format.MAXI_CODE))
    }
}
