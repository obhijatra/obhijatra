// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.shortFingerprint
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.assertFails
import java.io.IOException
import kotlinx.coroutines.awaitCancellation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

internal const val OFFICE = "https://192.168.1.10"

/** The server is inside an office and has made its certificate itself, below this authority. */
internal fun MadeUpServer.isInOffice(authority: String = "first", at: String = OFFICE) {
    url = at
    tls = listOf(authority)
    describe()
}

/** Runs a test with a phone in the Wi-Fi of such an office, which has not joined yet. */
internal fun inTheOffice(test: suspend Field.() -> Unit) = withNewPhone {
    server.isInOffice()
    server.addForm("form-1")
    shows = { "first" }
    test()
}

/** Joining a server that has made its certificate itself (contracts/osp-v1.md, section 3). */
class OfficeJoiningTest {
    private fun Field.newLink() = readLink(server.link(server.newCode()))

    private fun Field.typed() = readTyped("192.168.1.10", server.newCode())

    /** Everything that somebody in between can read. */
    private fun Field.listen(answer: Line = { server.handle(it) }): List<HttpRequest> {
        val heard = mutableListOf<HttpRequest>()
        line = { r ->
            heard += r
            answer(r)
        }
        return heard
    }

    private fun assertOnlyTheQuestion(heard: List<HttpRequest>) {
        assertEquals(listOf("GET $OFFICE/osp/v1/site"), heard.map { "${it.method} ${it.url}" })
        assertEquals(listOf(true), heard.map { it.headers.isEmpty() && it.body == null })
    }

    @Test
    fun `is like joining any other, with a link and with a typed code`() {
        inTheOffice {
            join()
            record()
            assertNull(sync().error)
            assertEquals(1, server.packages.records.size)
            assertEquals(listOf(OFFICE), questions)
            // The first was asked without a check. The second, with it, decided.
            assertEquals(2, asked("GET /site"))
        }
        inTheOffice {
            val found = device.findSite(typed())
            assertEquals(shortFingerprint(server.key.jwk.kid), found.fingerprint)
            engine = device.createVault(device.enrol(found.link).id, GOOD_PIN)
            assertNull(sync().error)
            assertEquals(1, server.devices.size)
        }
    }

    /** He passes on what the real server says, which is signed and true, and shows a certificate of his own. */
    @Test
    fun `gives nothing to somebody in between, and finds him before the person compares anything`() {
        for (isTyped in listOf(false, true)) {
            inTheOffice {
                val heard = listen()
                shows = { "his own" }
                assertFails(Code.CERTIFICATE_UNKNOWN) {
                    if (isTyped) device.findSite(typed()) else device.enrol(newLink())
                }
                assertOnlyTheQuestion(heard)
                assertEquals(0, server.devices.size)
                assertEquals(emptyList<Any>(), device.unfinished())
            }
        }
    }

    /** He is there only after the person has compared the fingerprint. */
    @Test
    fun `gives nothing to somebody who comes in between later`() = inTheOffice {
        val found = device.findSite(typed())
        questions.clear()
        val heard = listen()
        shows = { "his own" }
        assertFails(Code.CERTIFICATE_UNKNOWN) { device.enrol(found.link) }
        assertOnlyTheQuestion(heard)
        assertEquals(0, server.devices.size)
    }

    @Test
    fun `is stopped when another server answers, or shown to the person as another one`() = inTheOffice {
        val other = MadeUpServer(phone::now)
        other.isInOffice("his own")
        val heard = listen { other.handle(it) }
        shows = { "his own" }
        assertFails(Code.WRONG_SITE) { device.enrol(newLink()) }
        assertOnlyTheQuestion(heard)
        // Without a link nobody can know better than the person who compares this with the administrator's screen.
        val found = device.findSite(typed())
        assertEquals(shortFingerprint(other.key.jwk.kid), found.fingerprint)
        assertNotEquals(shortFingerprint(server.key.jwk.kid), found.fingerprint)
        assertTrue(other.log.all { it == "GET /osp/v1/site" })
    }

    /** His own description lets him in, and then he passes on the real one, whose letters the person would know. */
    @Test
    fun `shows nobody the letters of one site over the connection of another`() = inTheOffice {
        val other = MadeUpServer(phone::now)
        other.isInOffice("his own")
        shows = { "his own" }
        line = { if (questions.size > other.log.size) other.handle(it) else server.handle(it) }
        assertFails(Code.WRONG_SITE) { device.findSite(typed()) }
        assertEquals(listOf(1, 1), listOf(other, server).map { it.log.size })
    }

    @Test
    fun `asks once, and takes nothing for an answer that is none`() {
        val stranger: Line = { answer(200, "<html>Welcome to the printer</html>") }
        val answers = listOf<Line>(
            stranger,
            { throw IOException("nobody") },
            { throw DeviceError(Code.UNEXPECTED) },
            { answer(200, "{}") },
            { answer(200, """{"site":7}""") },
            { answer(200, """{"site":"a.b.c"}""") },
            { Reply(body = ByteArray(60_000) { '['.code.toByte() }) },
            { Reply(body = byteArrayOf(-1, 0, 7)) }
        )
        for ((i, said) in answers.withIndex()) {
            inTheOffice {
                val link = newLink()
                line = said
                assertFails(Code.CERTIFICATE_UNKNOWN) { device.enrol(link) }
                assertEquals("answer $i", listOf(OFFICE), questions)
            }
        }
    }

    @Test
    fun `does not wait for an answer that never comes`() = inTheOffice {
        val link = newLink()
        line = { awaitCancellation() }
        val start = phone.now()
        assertFails(Code.CERTIFICATE_UNKNOWN) { device.enrol(link) }
        assertEquals(30_000L, phone.now() - start)
    }

    /** The real server says that it has no authority of its own, or another one than the certificate comes from. */
    @Test
    fun `believes only an authority that the site has named`() {
        for (named in listOf(emptyList(), listOf("another"), listOf("1", "2", "3", "4", "first"))) {
            inTheOffice {
                server.tls = named
                assertFails(Code.CERTIFICATE_UNKNOWN) { device.enrol(newLink()) }
                assertEquals(listOf(OFFICE), questions)
                assertEquals(0, server.devices.size)
            }
        }
    }

    @Test
    fun `asks nobody when it is not about the authority`() = inTheOffice {
        val link = newLink()
        for (code in listOf(Code.CERTIFICATE_REFUSED, Code.NO_CONNECTION)) {
            shows = { null }
            line = { throw DeviceError(code) }
            assertFails(code) { device.enrol(link) }
        }
        assertEquals(emptyList<String>(), questions)
    }

    @Test
    fun `goes on without another question when the app was closed before there was a PIN`() = inTheOffice {
        device.start()
        val id = device.enrol(newLink()).id
        die()
        device.start()
        assertEquals(listOf(id), device.unfinished().map { it.id })
        engine = device.createVault(id, GOOD_PIN)
        assertNull(sync().error)
        record()
        assertNull(sync().error)
        assertEquals(1, server.packages.records.size)
        assertEquals(1, questions.size)
    }

    /** The office moved on while the person was looking for a PIN, and somebody else on this phone has heard of it. */
    @Test
    fun `starts with what was learned of the site before there was a PIN`() = inTheOffice {
        join(uuid(), "First")
        val id = device.enrol(newLink()).id
        pass(MINUTES)
        server.tls = listOf("first", "second")
        server.describe()
        // Still the old certificate, so the first person hears of it in the usual way.
        assertNull(sync().error)
        shows = { "second" }
        questions.clear()
        engine = device.createVault(id, GOOD_PIN)
        assertNull(sync().error)
        record()
        assertNull(sync().error)
        assertEquals(emptyList<String>(), questions)
    }

    /** Only a code that the server has taken says anew whom to believe. */
    @Test
    fun `changes nothing for the others while a code is not good`() = inTheOffice {
        join()
        val before = row().office
        pass(MINUTES)
        server.isInOffice("second")
        shows = { "second" }
        assertFails(Code.CODE_INVALID) { device.enrol(readLink(server.link("0000000000"))) }
        assertEquals(before, row().office)
        assertEquals(emptyList<Any>(), device.unfinished())
    }
}
