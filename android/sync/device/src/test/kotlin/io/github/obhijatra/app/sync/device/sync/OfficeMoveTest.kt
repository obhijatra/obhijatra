// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.with
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val NEW = "https://192.168.1.20"

/**
 * A server inside an office that has announced another address, and has nobody left at the old one. OfficeTest has the
 * moves during which both are there.
 */
class OfficeMoveTest {
    /** Who answers at the old address, and at the new one. Nobody does at first. */
    private class Places {
        var old: Line = noNetwork
        var new: Line = noNetwork
        val heard = mutableListOf<String>()
    }

    /** Somebody works at the office, and the server has told the phone its next address. Then it is switched off. */
    private fun announced(test: suspend Field.(Places) -> Unit) = inTheOffice {
        join()
        pass(MINUTES)
        server.describeAs(server.descriptor { with("""{"url":"$NEW"}""") })
        sync()
        assertEquals(NEW, row().movedTo)
        questions.clear()
        val places = Places()
        line = { r ->
            if (r.url.startsWith(NEW)) {
                places.heard += "${r.method} ${r.url.removePrefix(NEW)} ${r.headers}"
                places.new(r)
            } else {
                places.old(r)
            }
        }
        test(places)
    }

    /** The server starts again at its new address. */
    private fun Field.startsThere(places: Places, authority: String) {
        server.isInOffice(authority, NEW)
        shows = { url -> if (url.startsWith(NEW)) authority else "first" }
        places.new = { server.handle(it) }
    }

    @Test
    fun `is asked at the new address when it has a new authority there`() = announced { places ->
        val made = record()
        passInUse(7 * MINUTES)
        assertEquals(1, state.unsent)
        startsThere(places, "second")
        passInUse(6 * MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertNull(state.error)
        assertEquals(listOf(NEW), questions)
        assertEquals(NEW to listOf("second"), row().url to row().office.authorities)
        // From now on it is the address like any other.
        passInUse(MINUTES)
        server.isInOffice("third", NEW)
        shows = { "third" }
        val next = record()
        pass(6 * MINUTES)
        assertTrue(next.instance in server.packages.records)
        assertEquals(listOf(NEW, NEW), questions)
    }

    /** The router has given the old address to a printer, which has made a certificate as well. */
    @Test
    fun `is asked there also when a stranger has the old address`() = announced { places ->
        val printer = mutableListOf<String>()
        places.old = { r ->
            printer += "${r.method} ${r.url} ${r.headers}"
            answer(404)
        }
        shows = { url -> if (url.startsWith(NEW)) "first" else "the printer's" }
        val made = record()
        pass(MINUTES)
        assertEquals(Code.CERTIFICATE_UNKNOWN, state.error)
        startsThere(places, "second")
        val there = shows
        shows = { url -> if (url.startsWith(NEW)) there(url) else "the printer's" }
        pass(HOUR)
        assertNull(state.error)
        assertTrue(made.instance in server.packages.records)
        assertEquals(1, questions.count { it == NEW })
        assertEquals(setOf("GET $OFFICE/osp/v1/site {}"), printer.toSet())
    }

    /** He may even hand out the real description, word for word, but he has no certificate that fits it. */
    @Test
    fun `is not followed to a stranger, who hears the same question as rarely as elsewhere`() = announced { places ->
        val before = row()
        val real = server.descriptor { with("""{"url":"$NEW","tls":["first"]}""") }
        val other = MadeUpServer(phone::now, NEW).apply { isInOffice("his own", NEW) }
        val lies = listOf<Line>({ other.handle(it) }, { answer(200, """{"site":"$real"}""") }, { answer(404) })
        shows = { url -> if (url.startsWith(NEW)) "his own" else "first" }
        val made = record()
        for (lie in lies) {
            places.new = lie
            val asked = questions.size
            pass(24 * HOUR)
            assertTrue("${questions.size - asked} questions in a day", questions.size - asked in 1..15)
        }
        assertEquals(setOf(NEW), questions.toSet())
        assertEquals(setOf("GET /osp/v1/site {}"), places.heard.toSet())
        assertEquals(before.url, row().url)
        assertEquals(1, state.unsent)
        // The old one is there again after all.
        places.old = { server.handle(it) }
        pass(6 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    /** On the internet, and with a certificate for another date or name, no authority of an office would help. */
    @Test
    fun `is not asked when the phone refuses that certificate for another reason`() = announced { places ->
        places.new = { throw DeviceError(Code.CERTIFICATE_REFUSED) }
        shows = { null }
        record()
        pass(HOUR)
        sync()
        assertEquals(emptyList<String>(), questions)
    }

    /** What was lost at the old address is no reason to call the line at the new one a weak one. */
    @Test
    fun `is used at once when it is there, without a wait as on a line that breaks`() = announced { places ->
        record()
        passInUse(20 * MINUTES)
        assertEquals(1, state.unsent)
        startsThere(places, "first")
        record()
        pass(MINUTES)
        assertEquals(NEW, row().url)
        assertEquals(0 to 2, state.unsent to server.packages.records.size)
        assertEquals(emptyList<String>(), questions)
    }

    /** The same when somebody comes back to the office after the move. */
    @Test
    fun `is found by whoever comes back to the office`() = announced { places ->
        networkChanged(NetworkFacts(offline = true, metered = false, id = ""))
        val made = record()
        pass(HOUR)
        startsThere(places, "second")
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi-1"))
        pass(MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertEquals(listOf(NEW), questions)
    }
}
