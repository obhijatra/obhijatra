// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.files

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AcceptTest {
    private fun types(accept: String?) = Accept(accept).types(mapOf("pdf" to "application/pdf")::get)

    @Test
    fun androidIsAskedForTheSameKinds() {
        assertEquals(listOf("*/*"), types(null))
        assertEquals(listOf("*/*"), types(" "))
        assertEquals(listOf("audio/*"), types("audio/*"))
        assertEquals(listOf("image/*", "application/pdf"), types("image/*, .PDF"))
        assertEquals("a kind that Android does not know", listOf("*/*"), types(".pdf,.xyz"))
    }

    @Test
    fun whatWasChosenIsCheckedByNameAndKind() {
        val accept = Accept("image/*,.pdf,text/csv")
        assertTrue(accept.takes("photo", "image/heic"))
        assertTrue(accept.takes("Report.PDF", "application/octet-stream"))
        assertTrue(accept.takes(null, "Text/CSV"))
        assertFalse(accept.takes("song.mp3", "audio/mpeg"))
        assertFalse(accept.takes(null, "text/plain"))
        assertTrue(Accept(null).takes(null, "audio/mpeg"))
        assertTrue(Accept("audio/*,*/*").takes("photo", "image/heic"))
    }

    @Test
    fun photosAndFilmsHaveAWindowOfTheirOwn() {
        assertTrue(Accept("image/*").onlyPictures)
        assertTrue(Accept("image/png,image/jpeg").onlyPictures)
        assertTrue(Accept("video/*").onlyFilms)
        assertFalse(Accept("image/*,.pdf").onlyPictures)
        assertFalse(Accept(null).onlyPictures)
    }
}
