// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.hasText
import io.github.obhijatra.app.capture.TooLargeHere
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.AnswerFile
import java.io.IOException
import java.io.InputStream
import kotlin.random.Random
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

/** Pictures and sounds for which the memory of the phone has no room. */
internal class TooLargeTest : FormTest() {
    /** So many bytes, of which none exists before it is read. */
    private class Endless(private var left: Int) : InputStream() {
        override fun read(): Int = if (left-- > 0) 7 else -1

        override fun read(to: ByteArray, offset: Int, length: Int): Int {
            // Less than was asked for, as a file that is being decrypted gives it.
            val count = minOf(length, left, 5_000)
            if (count == 0) return -1
            left -= count
            return count
        }
    }

    private class NoRoom : InputStream() {
        override fun read(): Int = throw OutOfMemoryError()
    }

    @Test
    fun `what is held in pieces is the same file`() {
        for (size in listOf(0, 1, 65_536, 200_000)) {
            val bytes = Random(size).nextBytes(size)
            val held = InMemory.of(bytes.inputStream())
            assertEquals(size, held.size)
            assertArrayEquals(bytes, held.whole())
            assertEquals(-1, held.read(size.toLong(), ByteArray(4), 0, 4))
        }
        val bytes = Random(1).nextBytes(200_000)
        val held = InMemory.of(bytes.inputStream())
        val part = ByteArray(100_010)
        assertEquals(100_000, held.read(65_000, part, 10, 100_000))
        assertArrayEquals(bytes.copyOfRange(65_000, 165_000), part.copyOfRange(10, 100_010))
        assertEquals(5, held.read(199_995, part, 0, 100))
    }

    @Test
    fun `a file that is too large is not taken into memory to its end`() {
        assertEquals(InMemory.MOST, InMemory.of(Endless(InMemory.MOST)).size)
        val rest = Endless(Int.MAX_VALUE)
        assertThrows(TooLargeHere::class.java) { InMemory.of(rest) }
        assertThrows(TooLargeHere::class.java) { InMemory.of(NoRoom()) }
    }

    /** The files of the form are as they come from [open]. */
    private fun opened(form: TestForm, open: () -> InputStream): FillState {
        val files = object : FillHost by host {
            override fun formFile(name: String) = open()

            override suspend fun openFile(file: AnswerFile) = open()
        }
        return wait { FillState.open(form.load(files::formFile), files, scope) }
    }

    @Test
    fun `a picture and a sound that do not fit say so, and the form goes on`() {
        val media = mapOf("image" to "well.png", "audio" to "a.mp3")
        val form = TestForm().ask("look", "Look and listen", "দেখুন ও শুনুন", media = media)
            .choose("one", "Which one?", "কোনটি?", Triple("a", "Pond", "পুকুর"), picture = "well.png", sound = "a.mp3")
            .ask("name", "Your name", "আপনার নাম")
        for (open in listOf({ NoRoom() }, { Endless(InMemory.MOST + 1) })) {
            show(opened(form, open)) {
                val tooLarge = word(R.string.android_question_too_large_here)

                fun count(words: String) = ui.onAllNodes(hasText(words, substring = true)).fetchSemanticsNodes().size
                await { count(tooLarge) == 1 }
                press(R.string.fill_sound_play, "label" to "Look and listen")
                await { count(tooLarge) == 2 }

                next()
                await { count(tooLarge) == 1 }
                next()
                type("Asim")
                next()
                assertEquals(Stand.END, state.view.stand)
            }
        }
    }

    @Test
    fun `a file that cannot be read is not called too large`() {
        val form = TestForm().ask("look", "Look", "দেখুন", media = mapOf("image" to "well.png"))
        show(opened(form) { throw IOException("gone") }) {
            sees(R.string.fill_file_missing, "name" to "well.png")
            misses(R.string.android_question_too_large_here)
        }
    }
}
