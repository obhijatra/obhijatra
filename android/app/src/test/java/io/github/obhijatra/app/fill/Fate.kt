// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import android.graphics.Bitmap
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.io.ByteArrayOutputStream

/**
 * What the store meets when the [step]-th thing from now on is about to be written: the end of the app, or a full
 * disk. A full disk still gives what is on it; a dead app does nothing any more.
 *
 * @param code null when nothing breaks, and only something begins [elsewhere] at this moment.
 */
internal class Fate(private val step: Int, private val code: PhoneFault.Code?, private val elsewhere: () -> Unit = {}) :
    (String) -> Unit {
    val isDeath = code == PhoneFault.Code.STORAGE_UNAVAILABLE

    @Volatile
    var hasStruck = false
        private set
    private var steps = 0
    private var hasWritten = false

    /** Asked before every statement. What was written counts only when all of it does, at its COMMIT. */
    override fun invoke(sql: String) {
        val isWriting = sql != "COMMIT" && !sql.startsWith("SELECT")
        if (hasStruck && code != null && (isDeath || isWriting)) throw PhoneFault(code)
        if (hasStruck) return
        if (isWriting) hasWritten = true
        if (sql != "COMMIT" || !hasWritten) return
        hasWritten = false
        hasStruck = ++steps == step
        if (!hasStruck) return
        elsewhere()
        if (code != null) throw PhoneFault(code)
    }
}

/** A small picture; each [shade] is another one. */
internal class Photo(shade: Int) : CapturedFile {
    val bytes: ByteArray = ByteArrayOutputStream().also { to ->
        val picture = Bitmap.createBitmap(64, 48, Bitmap.Config.ARGB_8888)
        for (x in 0 until 64) {
            for (y in 0 until 48) picture.setPixel(x, y, (0xFF shl 24) or (x * 4 shl 16) or (y * 5 shl 8) or shade * 80)
        }
        picture.compress(Bitmap.CompressFormat.PNG, 100, to)
    }.toByteArray()
    override val name = null
    override val type = "image/png"
    override val size = null

    override fun open() = bytes.inputStream()
}
