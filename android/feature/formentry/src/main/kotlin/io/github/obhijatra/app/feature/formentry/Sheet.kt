// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.graphics.Bitmap
import android.graphics.Canvas as BitmapCanvas
import android.graphics.Paint
import androidx.annotation.StringRes
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.asAndroidPath
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.unit.IntSize
import androidx.core.graphics.createBitmap
import io.github.obhijatra.app.core.strings.R
import java.io.ByteArrayOutputStream
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal enum class Ink(@param:StringRes val words: Int, val colour: Color) {
    BLACK(R.string.fill_ink_black, Color(0xFF111111)),
    RED(R.string.fill_ink_red, Color(0xFFD11A1A)),
    BLUE(R.string.fill_ink_blue, Color(0xFF1450D2)),
    YELLOW(R.string.fill_ink_yellow, Color(0xFFFFD21F))
}

/** Where a finger went. The points are shares of the sheet's width and height, so that they fit any size of it. */
internal class Line(val ink: Ink) {
    val points = mutableStateListOf<Offset>()

    /** A curve through the middles between the points: a finger gives few of them when it is quick. */
    fun path(size: Size): Path = Path().apply {
        val at = points.map { Offset(it.x * size.width, it.y * size.height) }
        val first = at.firstOrNull() ?: return@apply
        moveTo(first.x, first.y)
        if (at.size == 1) lineTo(first.x + 0.1f, first.y)
        for ((a, b) in at.zipWithNext()) quadraticTo(a.x, a.y, (a.x + b.x) / 2, (a.y + b.y) / 2)
        if (at.size > 1) lineTo(at.last().x, at.last().y)
    }
}

/** What has been drawn, signed or typed, before it becomes a picture. */
internal class Sheet {
    val lines = mutableStateListOf<Line>()

    /** The name of someone who cannot or does not want to sign with a finger. */
    val name = TextFieldState()
    var ink by mutableStateOf<Ink?>(null)

    val isEmpty: Boolean get() = lines.isEmpty() && name.text.isBlank()

    fun undo() {
        lines.removeLastOrNull()
    }

    fun clear() {
        lines.clear()
        name.clearText()
    }

    /** [under] is the photo that the lines are on; without one they are on white paper. */
    suspend fun picture(under: ImageBitmap?, paper: IntSize): ByteArray = withContext(Dispatchers.Default) {
        val size = under?.let { IntSize(it.width, it.height) } ?: paper
        val bitmap = createBitmap(size.width, size.height)
        val canvas = BitmapCanvas(bitmap)
        canvas.drawColor(android.graphics.Color.WHITE)
        under?.let { canvas.drawBitmap(it.asAndroidBitmap(), 0f, 0f, null) }
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        if (name.text.isNotBlank()) canvas.write(name.text.trim().toString(), size, paint)
        paint.style = Paint.Style.STROKE
        paint.strokeWidth = size.width * THICKNESS
        paint.strokeCap = Paint.Cap.ROUND
        paint.strokeJoin = Paint.Join.ROUND
        for (line in lines) {
            paint.color = line.ink.colour.toArgb()
            canvas.drawPath(line.path(Size(size.width.toFloat(), size.height.toFloat())).asAndroidPath(), paint)
        }
        val out = ByteArrayOutputStream()
        val format = if (under == null) Bitmap.CompressFormat.PNG else Bitmap.CompressFormat.JPEG
        bitmap.compress(format, QUALITY, out)
        bitmap.recycle()
        out.toByteArray()
    }

    private fun BitmapCanvas.write(text: String, size: IntSize, paint: Paint) {
        paint.color = Ink.BLACK.colour.toArgb()
        paint.textAlign = Paint.Align.CENTER
        paint.textSize = size.height * 0.3f
        val room = size.width * 0.9f
        val width = paint.measureText(text)
        if (width > room) paint.textSize *= room / width
        drawText(text, size.width / 2f, size.height / 2f + paint.textSize / 3, paint)
    }

    companion object {
        /** Of the width of the sheet. */
        const val THICKNESS = 0.006f
        private const val QUALITY = 88
        val SIGNATURE = IntSize(1200, 480)
        val DRAWING = IntSize(1200, 1200)
    }
}
