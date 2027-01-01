// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.BackgroundResult
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.with
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val HOURS = 60 * MINUTES

/** Working with a server that has made its certificate itself: day by day, and when something about it changes. */
class OfficeTest {
    /** Somebody has joined, and nothing has been asked since. */
    private fun atWorkInTheOffice(test: suspend Field.() -> Unit) = inTheOffice {
        join()
        questions.clear()
        test()
    }

    private suspend fun Field.authorities() = row().office.authorities

    /** The server starts again with a new authority. */
    private suspend fun Field.renew(authority: String = "second") {
        pass(MINUTES)
        renewNow(authority)
    }

    private fun Field.renewNow(authority: String = "second") {
        server.isInOffice(authority)
        shows = { authority }
    }

    private suspend fun Field.sendsWell() {
        val made = record()
        assertNull(sync().error)
        assertTrue(made.instance in server.packages.records)
    }

    // ---- Day by day ----

    @Test
    fun `asks nobody again, whoever opens the app, and also in the background without a PIN`() = atWorkInTheOffice {
        sendsWell()
        line = noNetwork
        record()
        reopen(unlock = false)
        direct()
        sync()
        assertEquals(2, server.packages.records.size)
        line = noNetwork
        reopen(unlock = true)
        record()
        close()
        wake()
        direct()
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertEquals(3, server.packages.records.size)
        assertEquals(emptyList<String>(), questions)
    }

    // ---- A new authority ----

    @Test
    fun `asks once when the server has a new authority, and goes on`() = atWorkInTheOffice {
        renew()
        val made = record()
        pass(6 * MINUTES)
        assertNull(state.error)
        assertTrue(made.instance in server.packages.records)
        assertEquals(listOf(OFFICE), questions)
        assertEquals(listOf("second"), authorities())
    }

    /** The refusals before the question say nothing about the line, so they do not make it a weak one. */
    @Test
    fun `does not wait after that as on a line that breaks`() = atWorkInTheOffice {
        renew()
        val made = record()
        pass(MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertEquals(1, questions.size)
    }

    @Test
    fun `asks once although the button is pressed twice`() = atWorkInTheOffice {
        line = noNetwork
        val made = record()
        direct()
        renew()
        coroutineScope { repeat(2) { launch { assertNull(sync().error) } } }
        assertTrue(made.instance in server.packages.records)
        assertEquals(1, questions.size)
    }

    @Test
    fun `does so in the background as well`() = atWorkInTheOffice {
        line = noNetwork
        record()
        close()
        wake()
        renew()
        direct()
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertEquals(1, server.packages.records.size)
        assertEquals(1, questions.size)
    }

    @Test
    fun `asks nobody when it has heard of the new authority in time`() = atWorkInTheOffice {
        pass(MINUTES)
        server.tls = listOf("first", "second")
        server.describe()
        sync()
        shows = { "second" }
        sendsWell()
        assertEquals(emptyList<String>(), questions)
    }

    @Test
    fun `asks once for everybody at the site`() = inTheOffice {
        join(name = "First")
        val first = person
        join(name = "Second")
        questions.clear()
        renew()
        sendsWell()
        start(first, unlock = true)
        sendsWell()
        assertEquals(listOf(OFFICE), questions)
    }

    /** The check found everything well, and then a request was refused. So the connection is looked at again first. */
    @Test
    fun `asks soon when the server changes its authority in the middle of a round`() {
        for (requests in 1..6) {
            atWorkInTheOffice {
                line = noNetwork
                val made = record()
                pass(MINUTES)
                var left = requests
                line = { r -> server.handle(r).also { if (--left == 0) renewNow() } }
                sync()
                pass(MINUTES)
                assertTrue("after $requests", made.instance in server.packages.records)
                assertNull("after $requests", sync().error)
            }
        }
    }

    /** One of them learns of it in the middle of the other one's check, which has been refused until then. */
    @Test
    fun `sends for both when two at the site check the connection one after the other`() {
        for (later in listOf(100L, 800L, 1600L, 2900L)) {
            inTheOffice {
                join(name = "First")
                val first = engine
                join(name = "Second")
                val second = engine
                first.vault.unlock(GOOD_PIN)
                questions.clear()
                renew()
                engine = first
                val made = mutableListOf(record())
                delay(later)
                engine = second
                made += record()
                pass(MINUTES)
                assertEquals("$later ms", made.map { it.instance }.toSet(), server.packages.records.keys.toSet())
                assertEquals("$later ms", listOf(OFFICE), questions)
            }
        }
    }

    /** The site is on the internet now, or its administrator has got a certificate that the system knows. */
    @Test
    fun `forgets the authority when a newer description names none`() = atWorkInTheOffice {
        pass(MINUTES)
        server.tls = emptyList()
        server.describe()
        sync()
        assertEquals(emptyList<String>(), authorities())
        // Whoever still has the key of the old one is a stranger now.
        assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
        shows = { null }
        sendsWell()
    }

    // ---- Somebody in between ----

    /** For example with the key of an old authority, from a copy of the server that was not destroyed. */
    @Test
    fun `does not go back to an authority from the past`() = atWorkInTheOffice {
        val old = server.descriptor()
        renew()
        sync()
        assertEquals(listOf("second"), authorities())
        val before = row()
        val heard = mutableListOf<HttpRequest>()
        for (brought in listOf(old, server.descriptor { with("""{"iat":1,"tls":["first"]}""") })) {
            shows = { "first" }
            line = { r ->
                heard += r
                answer(200, """{"site":"$brought"}""")
            }
            record()
            assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
        }
        assertEquals(before.office, row().office)
        assertEquals(List(heard.size) { "GET $OFFICE/osp/v1/site" }, heard.map { "${it.method} ${it.url}" })
        assertTrue(heard.all { it.headers.isEmpty() && it.body == null })
    }

    @Test
    fun `believes no description that another key has signed, or that is about another site`() = atWorkInTheOffice {
        val thief = TestKey.make()
        val late = """{"iat":9000000000000,"tls":["his own"]}"""
        val honest = server.key
        val lies = mutableListOf(server.descriptor { with(late).with("""{"id":"another"}""") })
        lies += server.descriptor { with(late).with("""{"jwk":${thief.jwk.toJson()}}""") }
        server.key = thief
        lies += server.descriptor { with(late) }
        lies += server.descriptor { with(late).with("""{"jwk":${honest.jwk.toJson()}}""") }
        server.key = honest
        shows = { "his own" }
        for (lie in lies) {
            line = { answer(200, """{"site":"$lie"}""") }
            assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
            assertEquals(listOf("first"), authorities())
        }
        assertEquals(lies.size, questions.size)
    }

    /** The café has a printer at the same address, or another office its server. */
    @Test
    fun `leaves strangers with the same address alone, and goes on at once in the office`() = atWorkInTheOffice {
        val other = MadeUpServer(phone::now)
        other.isInOffice("theirs")
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi-2"))
        shows = { "theirs" }
        line = { other.handle(it) }
        val made = record()
        pass(24 * HOURS)
        assertEquals(Code.CERTIFICATE_UNKNOWN, state.error)
        assertTrue("${questions.size} questions in a day", questions.size in 1..15)
        assertTrue(other.log.all { it == "GET /osp/v1/site" })
        val asked = questions.size
        // Whoever presses the button wants to know now.
        sync()
        assertEquals(asked + 1, questions.size)

        shows = { "first" }
        direct()
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi-1"))
        pass(MINUTES)
        assertNull(state.error)
        assertTrue(made.instance in server.packages.records)
        assertEquals(asked + 1, questions.size)
    }

    /** The same in a café: by then it would wait for hours before it asks that stranger again. */
    @Test
    fun `asks at once in the office when the authority changed during a day elsewhere`() = atWorkInTheOffice {
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi-2"))
        shows = { "theirs" }
        line = { answer(404) }
        val made = record()
        pass(24 * HOURS)
        renew()
        direct()
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi-1"))
        pass(MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertEquals(listOf("second"), authorities())
    }

    @Test
    fun `asks nobody while it is only the line or the date`() = atWorkInTheOffice {
        record()
        for (what in listOf<Line>(noNetwork, { throw DeviceError(Code.CERTIFICATE_REFUSED) })) {
            line = what
            shows = { null }
            pass(2 * HOURS)
            sync()
        }
        assertEquals(Code.CERTIFICATE_REFUSED, state.error)
        assertEquals(emptyList<String>(), questions)
    }

    // ---- Two offices on one phone ----

    @Test
    fun `believes each office only what it has said about itself`() = inTheOffice {
        join(name = "First")
        val first = person
        // The phone goes to another office, whose server has the same address.
        val other = MadeUpServer(phone::now)
        other.isInOffice("theirs")
        shows = { "theirs" }
        val heard = mutableListOf<HttpRequest>()
        line = { r ->
            heard += r
            other.handle(r)
        }
        device.createVault(device.enrol(readLink(other.link(other.newCode()))).id, GOOD_PIN)
        assertEquals(listOf("first"), row(first).office.authorities)
        val second = device.people.value.map { it.id }.single { it != first }
        assertEquals(listOf("theirs"), row(second).office.authorities)
        // There the first person's records wait, and nobody hears of them. The second one goes on working meanwhile.
        questions.clear()
        record()
        assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
        assertEquals(setOf(OFFICE), questions.toSet())
        val sites = heard.filter { it.headers.isNotEmpty() }.map { it.office.site }.toSet()
        assertEquals(setOf(row(second).office.forRequests().site), sites)
        assertTrue(row(first).office.forRequests().site !in sites)
        assertEquals(1, other.devices.size)
    }

    // ---- The signing key ----

    @Test
    fun `follows a new signing key that the old one has announced`() = atWorkInTheOffice {
        val next = TestKey.make()
        server.nextKey = next
        pass(MINUTES)
        server.describe()
        sync()
        val old = server.key
        server.key = next
        server.nextKey = null
        renew()
        sendsWell()
        assertEquals(1, questions.size)
        assertEquals(listOf(next.jwk), row().office.keys)
        // The old key is worth nothing any more, also not with a later date.
        server.key = old
        renew("his own")
        assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
        assertEquals(listOf("second"), authorities())
    }

    @Test
    fun `needs a new code when it has missed both, which helps those who joined before as well`() = inTheOffice {
        val account = uuid()
        join(account)
        val before = person
        line = noNetwork
        val made = record()
        direct()
        val stolen = server.key
        server.key = TestKey.make()
        renew()
        assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)

        // Nobody has announced this key, so it counts only because the person has asked at the office and said yes.
        join(uuid(), "Somebody else", withNewKey = true)
        assertEquals(row().office, row(before).office)
        assertEquals(listOf(server.key.jwk), row(before).office.keys)
        start(before, unlock = true)
        sync()
        assertTrue(made.instance in server.packages.records)
        // Whoever has stolen the key before cannot name an authority to anybody here any more.
        server.key = stolen
        renew("his own")
        assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
        assertEquals(listOf("second"), authorities())
    }

    /** The server was set up again from a copy, or its clock was wrong. */
    @Test
    fun `takes the description that comes with a new code, however old it is`() = inTheOffice {
        server.ahead = 400 * DAYS
        server.describe()
        join(name = "First")
        val first = person
        server.ahead = 0
        renew()
        assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
        join(name = "Second")
        assertEquals(listOf("second"), row(first).office.authorities)
        start(first, unlock = true)
        sendsWell()
    }

    // ---- Another address ----

    @Test
    fun `follows the server to a new address with a new authority`() = atWorkInTheOffice {
        val new = "https://192.168.1.20"
        pass(MINUTES)
        val old: Line = { r -> server.handle(HttpRequest(r.method, r.url.replace(new, OFFICE), r.headers, r.body)) }
        line = old
        shows = { url -> if (url.startsWith(new)) "second" else "first" }
        server.put(
            "site",
            server.id,
            json(
                """{"name":"X","languages":["en"],"policy":{},
            "descriptor":"${server.descriptor { with("""{"url":"$new","tls":["first","second"]}""") }}"}"""
            )
        )
        sync()
        assertEquals(listOf("first", "second"), authorities())
        sync()
        assertEquals(new, row().url)
        sendsWell()
        // Nobody was asked there, nor followed there without a certificate that fits.
        assertEquals(emptyList<String>(), questions)
    }

    @Test
    fun `does not follow it to an address where a stranger answers, and asks him nothing`() = atWorkInTheOffice {
        val new = "https://192.168.1.20"
        shows = { url -> if (url.startsWith(new)) "his own" else "first" }
        val heard = mutableListOf<String>()
        between { next ->
            { r ->
                heard += r.url
                next(r)
            }
        }
        pass(MINUTES)
        server.put(
            "site",
            server.id,
            json(
                """{"name":"X","languages":["en"],"policy":{},
            "descriptor":"${server.descriptor { with("""{"url":"$new"}""") }}"}"""
            )
        )
        repeat(3) { sendsWell() }
        assertEquals(OFFICE, row().url)
        assertTrue(heard.none { it.startsWith(new) })
        assertEquals(emptyList<String>(), questions)
    }

    // ---- A wipe, a full disk, an app that dies ----

    @Test
    fun `still hands in what is left after a wipe, also to a new authority`() = atWorkInTheOffice {
        server.packages.fail = { "busy" }
        val made = record()
        server.order("c-1", """{"type":"wipe","records":"send"}""")
        sync()
        quiet()
        assertNull(row().wrapping)
        assertEquals(listOf("first"), authorities())
        renew()
        server.packages.fail = { null }
        pass(HOURS)
        assertTrue(made.instance in server.packages.records)
        assertEquals(1, questions.size)
        assertTrue(device.people.value.isEmpty())
    }

    @Test
    fun `says that the phone is full when it cannot note the new authority, and goes on later`() = atWorkInTheOffice {
        renew()
        val made = record()
        isDiskFull = { questions.isNotEmpty() }
        assertEquals(Code.STORAGE_FULL, sync().error)
        assertEquals(listOf("first"), authorities())
        isDiskFull = { false }
        sendsWell()
        assertEquals(listOf("second"), authorities())
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `goes on after the app died at any step of the change`() = runTest(timeout = 3.minutes) {
        var step = 0
        var isWhole = false
        while (!isWhole) {
            step++
            onNewPhone {
                server.isInOffice()
                server.addForm("form-1")
                shows = { "first" }
                join()
                line = noNetwork
                val made = record()
                direct()
                renew()
                var left = step
                killer = { --left == 0 }
                val who = person
                try {
                    sync()
                } catch (_: Died) {
                    // As it should be.
                }
                isWhole = !isDead
                die()
                start(who, unlock = true)
                assertNull("step $step", sync().error)
                assertTrue("step $step", made.instance in server.packages.records)
                assertEquals("step $step", listOf("second"), row().office.authorities)
            }
        }
        assertTrue("$step steps", step > 10)
    }
}
