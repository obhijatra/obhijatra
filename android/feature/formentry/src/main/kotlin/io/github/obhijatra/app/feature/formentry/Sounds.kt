// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.media.AudioAttributes
import android.media.MediaDataSource
import android.media.MediaPlayer
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FileOrigin
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Plays one sound at a time. It comes from memory, because the files of a record are encrypted and have no path. */
internal class Sounds(private val files: RecordFiles, private val scope: CoroutineScope) {
    /** The sound that plays or is about to. */
    var playing by mutableStateOf<String?>(null)
        private set
    var failed by mutableStateOf<String?>(null)
        private set
    private var player: MediaPlayer? = null

    fun ofForm(name: String) = toggle("form/$name") { files.formFile(name) }

    /** Whether the sound [name] of the form was the last that could not be played. */
    fun isFailed(name: String?) = name != null && failed == "form/$name"

    fun ofRecord(file: AnswerFile) = if (file.origin == FileOrigin.FORM) {
        ofForm(file.name)
    } else {
        toggle("record/${file.name}") { files.openFile(file) }
    }

    private fun toggle(key: String, open: suspend () -> InputStream?) {
        val wasPlaying = playing == key
        stop()
        if (wasPlaying) return
        playing = key
        failed = null
        scope.launch {
            val bytes = withContext(Dispatchers.IO) {
                try {
                    open()?.use(::readSome)
                } catch (_: IOException) {
                    null
                }
            }
            if (playing != key) return@launch
            if (bytes == null) fail(key) else start(key, bytes)
        }
    }

    private fun start(key: String, bytes: ByteArray) {
        val new = MediaPlayer()
        player = new
        new.setAudioAttributes(SPEECH)
        new.setOnPreparedListener { it.start() }
        new.setOnCompletionListener { if (player === it) stop() }
        new.setOnErrorListener { it, _, _ ->
            if (player === it) fail(key)
            true
        }
        try {
            new.setDataSource(InMemory(bytes))
            new.prepareAsync()
        } catch (_: IOException) {
            fail(key)
        } catch (_: IllegalStateException) {
            fail(key)
        }
    }

    private fun fail(key: String) {
        stop()
        failed = key
    }

    fun stop() {
        player?.release()
        player = null
        playing = null
    }

    private class InMemory(private val bytes: ByteArray) : MediaDataSource() {
        override fun readAt(position: Long, buffer: ByteArray, offset: Int, size: Int): Int {
            if (position >= bytes.size) return -1
            val count = minOf(size, bytes.size - position.toInt())
            bytes.copyInto(buffer, offset, position.toInt(), position.toInt() + count)
            return count
        }

        override fun getSize(): Long = bytes.size.toLong()

        override fun close() = Unit
    }

    private companion object {
        /** An hour of speech is smaller; more would not fit the memory of a cheap phone. */
        const val MOST = 30 * 1024 * 1024

        val SPEECH: AudioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()

        /** Null when it is too large to play here. */
        fun readSome(stream: InputStream): ByteArray? {
            val out = ByteArrayOutputStream()
            val piece = ByteArray(64 * 1024)
            while (true) {
                val count = stream.read(piece)
                if (count < 0) return out.toByteArray()
                if (out.size() + count > MOST) return null
                out.write(piece, 0, count)
            }
        }
    }
}
