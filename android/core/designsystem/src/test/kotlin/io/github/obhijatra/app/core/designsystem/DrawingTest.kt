// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.graphics.drawable.AdaptiveIconDrawable
import android.graphics.drawable.Drawable
import android.graphics.fonts.Font
import android.graphics.fonts.FontFamily
import androidx.compose.ui.graphics.Canvas as ComposeCanvas
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.rememberTextMeasurer
import java.io.File
import kotlin.math.hypot
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** The fonts and the app's mark, drawn and then measured by their ink. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "w360dp-h800dp-xhdpi")
class DrawingTest {
    private val styles = mapOf(
        "display" to DsType.display, "headlineL" to DsType.headlineL, "headlineS" to DsType.headlineS,
        "title" to DsType.title, "titleS" to DsType.titleS, "bodyL" to DsType.bodyL, "body" to DsType.body,
        "label" to DsType.label, "caption" to DsType.caption
    )

    /** Signs far above and far below their letters, alone and stacked, as they are written in real words. */
    private val tall =
        "ঊর্ধ্ব কৈশোরী ষ্ট্রি স্ত্রী ভ্রূণ শ্রদ্ধাঞ্জলি উঁচু দুর্গাপূজা রৌদ্র র্কীর্ণ Ågård".split(' ')

    @Test
    fun noSignIsCutOffAtAnySize() {
        for (scale in listOf(1f, 2f)) {
            RuntimeEnvironment.setFontScale(scale)
            measure { measurer ->
                for ((name, style) in styles) {
                    for (word in tall) {
                        val outside = inkOutsideItsLines(measurer, word, style)
                        assertTrue("$word in $name at $scale: $outside pixels stand out", outside <= 0)
                    }
                }
            }
        }
    }

    private fun measure(check: (TextMeasurer) -> Unit) = runComposeUiTest {
        lateinit var measurer: TextMeasurer
        setContent { measurer = rememberTextMeasurer() }
        runOnIdle { check(measurer) }
    }

    /** By how many pixels the ink stands out of the room that the text takes; negative if it stays inside. */
    private fun inkOutsideItsLines(measurer: TextMeasurer, text: String, style: TextStyle): Int {
        val layout = measurer.measure(text, style)
        val around = 60
        val ink = ink(layout.size.width + 2 * around, layout.size.height + 2 * around) { canvas ->
            canvas.translate(around.toFloat(), around.toFloat())
            layout.multiParagraph.paint(ComposeCanvas(canvas))
        }
        assertTrue("nothing was drawn for $text", ink.isNotEmpty())
        return maxOf(around - ink.minOf { it.second }, ink.maxOf { it.second } + 1 - around - layout.size.height)
    }

    @Test
    fun theFontsHaveEveryLetterThatPeopleWrite() {
        val latin = (0x20..0x7E) + (0xA0..0x17F) + "–—‘’“”•…€₹×÷".map { it.code }
        val bangla = (0x981..0x983) + (0x985..0x98C) + listOf(0x98F, 0x990) + (0x993..0x9A8) + (0x9AA..0x9B0) +
            listOf(0x9B2, 0x9B6, 0x9B7, 0x9B8, 0x9B9, 0x9BC, 0x9BE, 0x9C7, 0x9C8, 0x9CB, 0x9CC, 0x9CD, 0x9CE, 0x9DC) +
            listOf(0x9DD, 0x9DF, 0x9F3, 0x964) + (0x9BF..0x9C4) + (0x9E6..0x9F1)
        for (id in listOf(R.font.noto_sans_regular, R.font.noto_sans_semibold)) assertHas(id, latin)
        for (id in listOf(R.font.noto_sans_bengali_regular, R.font.noto_sans_bengali_semibold)) assertHas(id, bangla)
    }

    private fun assertHas(font: Int, letters: List<Int>) {
        val file = Font.Builder(RuntimeEnvironment.getApplication().resources, font).build()
        val face = Typeface.CustomFallbackBuilder(
            FontFamily.Builder(file).build()
        ).build()
        val paint = Paint().apply { typeface = face }
        val missing = letters.filterNot { paint.hasGlyph(String(Character.toChars(it))) }.map { it.toString(16) }
        assertEquals(emptyList<String>(), missing)
    }

    @Test
    fun theLauncherIconKeepsItsMarkInsideEveryShape() {
        val icon = drawable(R.mipmap.ds_launcher) as AdaptiveIconDrawable
        assertEquals(Color.parseColor("#146683"), bitmap(icon, 432).getPixel(216, 40))
        save(icon, "launcher")
        for (layer in listOf(icon.foreground, icon.monochrome!!)) {
            layer.setBounds(0, 0, 432, 432)
            val ink = ink(432, 432, layer::draw)
            // Android promises to show a circle of 66 of the 108 parts.
            val farthest = ink.maxOf { (x, y) -> hypot(x - 215.5, y - 215.5) }
            assertTrue("the mark reaches $farthest of 132 pixels", farthest in 90.0..132.0)
        }
    }

    @Test
    fun theNotificationMarkFillsItsSquare() {
        val mark = drawable(R.drawable.ds_notification)
        mark.setBounds(0, 0, 96, 96)
        val ink = ink(96, 96, mark::draw)
        assertTrue(ink.minOf { it.first } in 4..12 && ink.maxOf { it.first } in 84..92)
        assertTrue(ink.minOf { it.second } in 4..12 && ink.maxOf { it.second } in 84..92)
        save(mark, "notification")
    }

    @Test
    fun theStartPictureShowsTheMarkInTheMiddle() {
        val start = drawable(R.drawable.ds_start)
        val picture = Bitmap.createBitmap(720, 1600, Bitmap.Config.ARGB_8888)
        start.setBounds(0, 0, 720, 1600)
        start.draw(Canvas(picture))
        assertEquals(Color.parseColor("#146683"), picture.getPixel(360, 800 - 80))
        assertEquals(picture.getPixel(0, 0), picture.getPixel(360, 800 - 100))
        save(picture, "start")
    }

    private fun drawable(id: Int): Drawable = RuntimeEnvironment.getApplication().getDrawable(id)!!

    private fun ink(width: Int, height: Int, draw: (Canvas) -> Unit): List<Pair<Int, Int>> {
        val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        draw(Canvas(bitmap))
        val pixels = IntArray(width * height).also { bitmap.getPixels(it, 0, width, 0, 0, width, height) }
        // The softest edge of a letter is seen by nobody.
        return pixels.indices.filter { Color.alpha(pixels[it]) > 40 }.map { it % width to it / width }
    }

    private fun bitmap(drawable: Drawable, size: Int): Bitmap {
        val bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        drawable.setBounds(0, 0, size, size)
        drawable.draw(Canvas(bitmap))
        return bitmap
    }

    private fun save(drawable: Drawable, name: String) = save(bitmap(drawable, 432), name)

    private fun save(bitmap: Bitmap, name: String) {
        val file = File("build/outputs/roborazzi/$name.png").apply { parentFile!!.mkdirs() }
        file.outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }
}
