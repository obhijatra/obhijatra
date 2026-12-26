// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import java.io.File
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.time.measureTime
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment

/** Files on their way between the store, the form and the disk. */
internal class StoredFilesTest : FillTest() {
    private fun villages(rows: Int): ByteArray = buildString {
        append("name,label\n")
        repeat(rows) { append("v$it,Village number $it\n") }
    }.encodeToByteArray()

    private fun withList(csv: ByteArray): () -> Unit = {
        val file = app.server.addFile(csv).toString().removePrefix("{")
        val attachment = """{"name":"villages.csv","type":"text/csv",$file"""
        publish(change = """{"attachments":[$attachment]}""", xform = Forms.village("form-1"))()
    }

    @Test
    fun `a form with a list of 5,000 rows opens in good time, and the next record at once`() {
        join(withList(villages(5_000)))
        lateinit var place: Shown
        val first = measureTime { place = Shown(Task.New("form-1")).arrive() }
        var second = Duration.INFINITE
        place.onScreen {
            sees("Which village?")
            type("Which village?", "number 4999")
            press("Village number 4999")
            pass("Which village?")
            finish()
            second = measureTime {
                place.holder.another()
                place.arrive()
            }
        }
        report("5,000 rows: $first, then $second")
        // Generous, because machines that run tests are busy. A phone of the cheapest kind is measured elsewhere.
        assertTrue("$first", first < 10.seconds)
        assertTrue("$second", second < first && second < 2.seconds)
        sync()
        assertTrue("<village>v4999</village>" in app.server.packages.records.values.single().xml)
    }

    private fun report(line: String) =
        File("build/outputs/pictures").apply { mkdirs() }.resolve("times.txt").writeText(line + "\n")

    @Test
    fun `only the form's own files are found, and only by their names`() {
        val csv = villages(3)
        join(withList(csv))
        val version = wait { vault.library.form("form-1")!!.ready!! }
        val files = StoredFiles(vault, version) { null }

        // The form engine and the screens ask on threads that may wait.
        fun find(name: String) = wait { withContext(Dispatchers.IO) { files.formFile(name)?.use { it.readBytes() } } }
        assertArrayEquals(csv, find("villages.csv"))
        listOf("other.csv", "../villages.csv", "/villages.csv", "", ".").forEach { assertNull(it, find(it)) }
    }

    @Test
    fun `nothing readable of a record is on the disk, neither while it is open nor afterwards`() {
        join(publish())
        val place = Shown(Task.New("form-1")).arrive()
        place.onScreen {
            fillIn("Three Palms")
            until("Saving") { drafts().any { "<name>Three Palms</name>" in it.answers.xml } }
            assertNothingReadable()
            finish()
        }
        place.close()
        assertNothingReadable()
        wait { app.session.lock() }
        assertNothingReadable()
    }

    private fun assertNothingReadable() {
        val context = RuntimeEnvironment.getApplication()
        val folders = listOf(app.phone.folder, context.dataDir, context.cacheDir, context.filesDir)
        val files = folders.flatMap { folder -> folder.walk().filter(File::isFile) }
        assertTrue("The store is not there", files.any { it.extension == "db" })
        // From the middle of the picture, as its beginning is the same in every picture.
        val picture = Photo(0).bytes.let { it.copyOfRange(it.size / 2, it.size / 2 + 32) }
        files.forEach { file ->
            val content = file.readBytes()
            assertFalse("An answer is in $file", content.has("Three Palms".encodeToByteArray()))
            assertFalse("The photo is in $file", content.has(picture))
        }
    }

    private fun ByteArray.has(part: ByteArray): Boolean =
        (0..size - part.size).any { at -> part.indices.all { this[at + it] == part[it] } }

    @Test
    fun `the cache is emptied, whatever is in it`() {
        val cache = folder.newFolder()
        File(cache, "photo.jpg").writeText("x")
        File(cache, "deep/deeper").mkdirs()
        File(cache, "deep/deeper/voice.m4a").writeText("x")
        forgetCache(cache)
        assertEquals(emptyList<File>(), cache.listFiles()!!.toList())
        // There may be none yet.
        forgetCache(File(cache, "none"))
    }
}
