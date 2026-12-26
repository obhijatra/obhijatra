// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.code

import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import kotlinx.coroutines.channels.Channel

/** What came of looking at the camera's pictures. */
internal sealed interface Sighting {
    data class Read(val code: ScannedCode) : Sighting

    /** This phone cannot read codes at all; looking on makes no sense. */
    data object Impossible : Sighting
}

/**
 * Looks for codes in the camera's pictures, on a thread of its own. CameraX brings the latest picture when the one
 * before is done with. Each code is told once, however long it stays in view.
 */
internal class CodeWatcher(newReader: () -> CodeReader, private val clock: () -> Long) : ImageAnalysis.Analyzer {
    private val reader by lazy(LazyThreadSafetyMode.NONE, newReader)
    private val told = mutableSetOf<ScannedCode>()
    private var last: Long? = null
    private var impossible = false

    val sightings = Channel<Sighting>(Channel.UNLIMITED)

    override fun analyze(frame: ImageProxy) = frame.use {
        val now = clock()
        val pausing = last.let { it != null && now - it < PAUSE }
        if (!pausing && !impossible) {
            look(frame)
            last = now
        }
    }

    private fun look(frame: ImageProxy) {
        try {
            val code = reader.read(frame).pointedAt() ?: return
            if (told.add(code)) sightings.trySend(Sighting.Read(code))
        } catch (_: LinkageError) {
            impossible = true
            sightings.trySend(Sighting.Impossible)
        }
    }

    private companion object {
        /** Milliseconds between two looks. More would only make a cheap phone hot. */
        const val PAUSE = 100L
    }
}
