// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.assertFails
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Fetching the files that forms need. */
class DownloadTest {
    private val large = noise(5 shl 20)
    private val gone = """{"sha256":"${"f".repeat(64)}","size":10}"""

    private suspend fun Field.read(version: String, name: String): ByteArray? =
        vault.library.attachment(version, name)?.use { it.readBytes() }

    private suspend fun Field.textOf(version: String, name: String) = read(version, name)?.decodeToString()

    private fun Field.offer(id: String, change: String, xform: String = id) = server.addForm(id, change, xform)

    @Test
    fun `goes on where the connection broke, and checks the hash`() = withNewPhone {
        val file = server.addFile(large)
        offer("form-1", """{"attachments":[${attachment("map.jpg", "image/jpeg", file)}]}""")
        val asked = mutableListOf<String?>()
        var left = 3
        between(
            at("GET", "/blobs/${file.sha256}") { next ->
                { r ->
                    asked += r.headers["Range"]
                    val whole = next(r)
                    // Half of what was asked for arrives, then the connection breaks.
                    if (left-- > 0) whole.cut(whole.body.size / 2) else whole
                }
            }
        )
        join()
        assertEquals(Code.NO_CONNECTION to 1, state.error to state.formFilesMissing)
        repeat(3) { sync() }
        assertNull(state.error)
        assertEquals(0, state.formFilesMissing)
        assertEquals(listOf("bytes=0-262143", "bytes=131072-262143"), asked.take(2))
        assertArrayEquals(large, read("form-1-v1", "map.jpg"))
    }

    @Test
    fun `copes with a server that ignores ranges`() = withNewPhone {
        val file = server.addFile(large)
        offer("form-1", """{"attachments":[${attachment("map.jpg", "image/jpeg", file)}]}""")
        between(at("GET", "/blobs/${file.sha256}", always { Reply(200, large) }))
        join()
        assertNull(state.error)
        assertEquals(0, state.formFilesMissing)
    }

    @Test
    fun `fetches a file once, however many forms use it, and an empty one not at all`() = atWork({
        val shared = addFile("the same picture".utf8())
        val empty = addFile(ByteArray(0))
        val two = "${attachment("logo.png", "image/png", shared)},${attachment("empty.csv", "text/csv", empty)}"
        addForm("form-1", """{"attachments":[$two]}""", "one")
        addForm("form-2", """{"attachments":[${attachment("other-name.png", "image/png", shared)}]}""", "two")
    }) {
        assertEquals(3, asked("GET /blobs/"))
        assertEquals("the same picture", textOf("form-1-v1", "logo.png"))
        assertEquals("the same picture", textOf("form-2-v1", "other-name.png"))
        assertEquals("", textOf("form-1-v1", "empty.csv"))
        server.delete("form", "form-1")
        sync()
        assertEquals("the same picture", textOf("form-2-v1", "other-name.png"))
    }

    @Test
    fun `throws a damaged file away, goes on with the others, and tries again later`() = withNewPhone {
        val file = server.addFile("a small picture".utf8())
        offer("form-1", """{"attachments":[${attachment("a.png", "", file)}]}""")
        offer("form-2", "{}", "a much longer form definition, which is fetched later")
        offer("form-3", """{"attachments":[{"name":"gone.png","type":"",${gone.drop(1)}]}""")
        between(
            at("GET", "/blobs/${file.sha256}", times(1, always { Reply(200, "a SMALL picture".utf8()) }))
        )
        join()
        val ready = vault.library.forms().associate { it.id to it.ready }
        assertEquals(mapOf("form-1" to null, "form-2" to "form-2-v1", "form-3" to null), ready)
        assertEquals(2, state.formFilesMissing)
        assertFails(Code.FORM_NOT_READY) { read("form-1-v1", "a.png") }
        pass(6 * MINUTES)
        assertEquals("form-1-v1", vault.library.form("form-1")?.ready)
        assertEquals(1, state.formFilesMissing)
    }

    @Test
    fun `keeps the old version usable until the new one is complete`() = atWork {
        val file = server.addFile(large)
        val next = """{"version_id":"form-1-v2","attachments":[${attachment("map.jpg", "", file)}]}"""
        offer("form-1", next, "second version")
        between(at("GET", "/blobs/${file.sha256}") { noNetwork })
        sync()
        assertEquals("form-1-v1" to large.size.toLong(), vault.library.form("form-1")?.run { ready to missing })
        direct()
        sync()
        assertEquals("form-1-v2" to 0L, vault.library.form("form-1")?.run { ready to missing })
        sync()
        assertEquals(listOf("form-1-v2"), vault.db.read { tx -> Tables.versions.all(tx) }.map { it.id })
    }

    @Test
    fun `asks for news when the server does not have a file any more`() = atWork {
        fun form(version: String, file: String) =
            """{"version_id":"$version","attachments":[{"name":"map.jpg","type":"",${file.drop(1)}]}"""
        val old = server.addFile("old map".utf8())
        offer("form-1", form("form-1-v2", "$old"), "second")
        // The form is published again between the page and the download.
        between(
            at(
                "GET",
                "/blobs/${old.sha256}",
                times(1) { next ->
                    { r ->
                        server.files -= old.sha256
                        offer("form-1", form("form-1-v3", "${server.addFile("new map".utf8())}"), "third")
                        next(r)
                    }
                }
            )
        )
        sync()
        pass(1000)
        assertEquals("form-1-v3", vault.library.form("form-1")?.ready)
        assertNull(state.error)
        assertEquals(0, state.formFilesMissing)
        assertEquals("new map", textOf("form-1-v3", "map.jpg"))
        // A file that stays away is asked for less and less often, and is not a reason for more pulls.
        offer("form-1", form("form-1-v4", gone), "fourth")
        sync()
        server.log.clear()
        pass(2 * MINUTES)
        assertTrue(asked("GET /pull") < 3)
        assertEquals("new map", textOf("form-1-v3", "map.jpg"))
    }
}
