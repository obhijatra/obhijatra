// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.media.AudioAttributes
import android.media.MediaDataSource
import android.media.MediaPlayer
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.capture.TooLargeHere
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FileOrigin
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

    /** What [failed] is larger than the memory of the phone has room for. */
    var isTooLarge by mutableStateOf(false)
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
            var hasNoRoom = false
            val sound = withContext(Dispatchers.IO) {
                try {
                    open()?.use(InMemory::of)
                } catch (_: TooLargeHere) {
                    hasNoRoom = true
                    null
                } catch (_: IOException) {
                    null
                }
            }
            if (playing != key) return@launch
            isTooLarge = hasNoRoom
            if (sound == null) fail(key) else start(key, sound)
        }
    }

    private fun start(key: String, sound: InMemory) {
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
            new.setDataSource(Source(sound))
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

    private class Source(private val sound: InMemory) : MediaDataSource() {
        override fun readAt(position: Long, buffer: ByteArray, offset: Int, size: Int): Int =
            sound.read(position, buffer, offset, size)

        override fun getSize(): Long = sound.size.toLong()

        override fun close() = Unit
    }

    private companion object {
        val SPEECH: AudioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()
    }
}

/** Said below a button that has just not been able to play the sound [key], which is called [label]. */
@Composable
internal fun SoundFault(sounds: Sounds, key: String, label: String) {
    if (sounds.failed != key) return
    val failed = words(R.string.fill_sound_failed, "label" to label)
    if (sounds.isTooLarge) {
        DsNotice(words(R.string.android_question_too_large_here), tone = Tone.WARNING, heading = failed)
    } else {
        DsNotice(failed, tone = Tone.WARNING)
    }
}
