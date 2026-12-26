// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ServerFacts
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.with
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * What a server may change after a phone has joined it: its signing key, its address and its rules. And what
 * somebody else may not.
 */
class SiteTest {
    private suspend fun Field.trusted() = row().siteKeys.map { it.kid }

    /** Sends every phone this description, whoever has signed it. */
    private fun MadeUpServer.describeAs(descriptor: String) =
        put("site", id, json("""{"name":"X","languages":["en"],"policy":{},"descriptor":"$descriptor"}"""))

    private suspend fun Field.recordAndSync(): Made = record().also { sync() }

    // ---- The description of the server ----

    @Test
    fun `is ignored unless a trusted key signed it for this server`() = atWork {
        val before = row()
        val thief = TestKey.make()
        val key = server.key
        val late = """{"iat":9000000000000}"""
        val away = """{"url":"https://thief.example.org"}"""
        val honest = server.descriptor { with(late).with("""{"seal":[]}""") }.split('.')[1]
        val payload = json(text(checkNotNull(fromBase64url(honest))))
        val lies = listOf(
            // Another key, with its own name on it or on the old one.
            sign(Kind.SITE, payload.with("""{"jwk":${thief.jwk.toJson()}}"""), thief),
            sign(Kind.SITE, payload, thief),
            // The right key, but another server, a key it does not sign with, or an old description.
            server.descriptor { with(late).with(away).with("""{"id":"another"}""") },
            server.descriptor { with(late).with(away).with("""{"jwk":${thief.jwk.toJson()}}""") },
            server.descriptor { with(away).with("""{"iat":1}""") },
            sign(Kind.PAGE, payload.with(away), key),
            "nonsense"
        )
        for ((n, lie) in lies.withIndex()) {
            server.describeAs(lie)
            sync()
            assertNull("lie $n", state.error)
            val now = row()
            assertEquals("lie $n", before.siteKeys to before.seal, now.siteKeys to now.seal)
            assertEquals("lie $n", before.siteIat to before.url, now.siteIat to now.url)
            assertNull("lie $n", now.movedTo)
        }
    }

    @Test
    fun `can change the key - both are believed until the new one has signed a page`() = atWork {
        val old = server.key
        val next = TestKey.make()
        server.nextKey = next
        server.describe()
        sync()
        assertEquals(listOf(old.jwk.kid, next.jwk.kid), trusted())
        // Still the old one, for as long as the administrator wants.
        recordAndSync()
        assertEquals(listOf("sent"), states())
        assertEquals(listOf(old.jwk.kid, next.jwk.kid), trusted())

        server.key = next
        server.nextKey = null
        recordAndSync()
        assertEquals(listOf("sent", "sent"), states())
        assertEquals(listOf(next.jwk.kid), trusted())

        // Whoever finds the old key later can do nothing with it.
        server.key = old
        sync()
        assertEquals(Code.BAD_PAGE, state.error)
        recordAndSync()
        assertEquals(1, state.unsent)
        server.key = next
        sync()
        assertEquals(0 to null, state.unsent to state.error)
    }

    @Test
    fun `is told to the person while the store is open, with the key and the address of today`() = atWork {
        val old = server.key.jwk.kid
        assertEquals(ServerFacts(server.url, old, devices.single()), vault.server())
        server.nextKey = TestKey.make()
        server.describe()
        sync()
        assertEquals(old, vault.server().fingerprint)
        server.key = checkNotNull(server.nextKey)
        server.nextKey = null
        answersAtNewAddress()
        announce(new)
        sync()
        assertEquals(ServerFacts(new, server.key.jwk.kid, devices.single()), vault.server())
        vault.lock()
        assertFails(Code.LOCKED) { vault.server() }
    }

    @Test
    fun `can call off a change of the key`() = atWork {
        val next = TestKey.make()
        server.nextKey = next
        server.describe()
        sync()
        assertEquals(2, trusted().size)
        server.nextKey = null
        pass(MINUTES)
        server.describe()
        sync()
        assertEquals(listOf(server.key.jwk.kid), trusted())
        server.key = next
        sync()
        assertEquals(Code.BAD_PAGE, state.error)
    }

    @Test
    fun `can be a page of the new key that the phone missed the announcement of`() = atWork {
        server.key = TestKey.make()
        server.describe()
        sync()
        // The phone cannot tell this from a thief. Its records are safe, and it says what is wrong.
        assertEquals(Code.BAD_PAGE, state.error)
        recordAndSync()
        assertEquals(listOf("waiting"), states())
    }

    @Test
    fun `names keys to seal records to, and every one of them can open what is finished then`() = atWork {
        val second = TestIdentity.make()
        val third = TestIdentity.make()

        suspend fun assertReadable(vararg expected: Boolean) {
            recordAndSync()
            val id = server.packages.manifests().last()["package"].asText().orEmpty()
            val holders = listOf(server.identity, second, third)
            assertEquals(expected.toList(), holders.map { server.canOpen(id, it) })
        }
        assertReadable(true, false, false)

        // While it changes its key it names the old and the new one. No form has to say anything.
        server.seal = listOf(server.identity.recipient, second.recipient)
        pass(MINUTES)
        server.describe()
        sync()
        assertReadable(true, true, false)
        // An older description takes nothing back, and one with a key of another kind counts for nothing.
        for (change in listOf(
            """{"iat":1,"seal":["${third.recipient}"]}""",
            """{"seal":["${third.recipient}","age1classic"]}""",
            """{"seal":[]}"""
        )) {
            server.describeAs(server.descriptor { with(change) })
            sync()
            assertReadable(true, true, false)
        }
        // Whatever a form that is not end-to-end encrypted says about keys is passed over.
        server.addForm("form-1", """{"encryption":{"mode":"sealed","recipients":["${third.recipient}"]}}""")
        sync()
        assertTrue(state.keysChanged.isEmpty())
        assertReadable(true, true, false)
    }

    @Test
    fun `is recognised by any key that the phone trusts, while the server changes its key`() = atWork {
        val old = server.key
        val next = TestKey.make()
        server.nextKey = next
        server.describe()
        sync()
        // New codes use the new key already; this phone still gets pages signed by the old one.
        server.key = next
        server.nextKey = old
        recordAndSync()
        assertEquals(Connection.FAIR, state.connection)
        assertEquals(0 to null, state.unsent to state.error)

        // Another server with the same ID is not the same server.
        server.key = TestKey.make()
        server.nextKey = null
        record()
        pass(11 * MINUTES)
        assertEquals(Connection.OFFLINE to 1, state.connection to state.unsent)
    }

    // ---- The address ----

    private val new = "https://new.example.org"

    /** The server answers at both addresses. */
    private fun Field.answersAtNewAddress() = between { next ->
        { r -> next(HttpRequest(r.method, r.url.replace(new, server.url), r.headers, r.body)) }
    }

    /** The office announces an address, and says so to every phone. */
    private suspend fun Field.announce(url: String?) {
        pass(MINUTES)
        server.describeAs(server.descriptor { if (url == null) this else with("""{"url":"$url"}""") })
        sync()
    }

    @Test
    fun `may name a new address, which the phone uses once the server really answers there`() = atWork {
        for (nothing in listOf("", "http://plain.example.org", "nonsense")) {
            announce(nothing)
            recordAndSync()
            assertEquals(0 to null, state.unsent to state.error)
            assertNull(row().movedTo)
        }
        val home = server.url
        announce(new)
        // Nobody is there yet: it goes on where it is.
        recordAndSync()
        assertEquals(0 to null, state.unsent to state.error)
        assertEquals(home, row().url)

        answersAtNewAddress()
        reopen(unlock = false)
        sync()
        assertEquals(new, row().url)
        vault.unlock(GOOD_PIN)
        // The old address may go now.
        val both = line
        line = { r -> if (r.url.startsWith(home)) noNetwork(r) else both(r) }
        recordAndSync()
        assertEquals(0 to null, state.unsent to state.error)
        reopen(unlock = true)
        recordAndSync()
        assertEquals(0 to null, state.unsent to state.error)
        // And back again, in the same way.
        direct()
        answersAtNewAddress()
        announce(null)
        sync()
        assertEquals(home, row().url)
    }

    @Test
    fun `is not followed to an address where another server answers`() = atWork {
        val home = server.url
        val stranger = MadeUpServer(phone::now, new)
        between { next -> { r -> if (r.url.startsWith(new)) stranger.handle(r) else next(r) } }
        announce(new)
        recordAndSync()
        assertEquals(home, row().url)
        assertEquals(0 to null, state.unsent to state.error)
        // It hears nothing but the question who is there: no request that this phone has signed.
        assertEquals(setOf("GET /osp/v1/hello"), stranger.log.toSet())
    }

    @Test
    fun `may name another address from the beginning, or none at all`() {
        withNewPhone {
            server.addForm("form-1")
            server.announces = false
            join()
            assertEquals(server.url to null, row().run { url to movedTo })
        }
        withNewPhone {
            // The administrator joined people by the address inside the office.
            val inside = "https://inside.example.org"
            val outside = server.url
            line = { r ->
                val url = if (r.url.startsWith(inside)) r.url.replace(inside, outside) else "nowhere"
                server.handle(HttpRequest(r.method, url, r.headers, r.body))
            }
            device.start()
            val link = server.link(server.newCode()).replace(outside, inside)
            val enrolment = device.enrol(readLink(link))
            val engine = device.createVault(enrolment.id, GOOD_PIN)
            assertNull(engine.sendNow(true).error)
            val row = engine.vault.personRow()
            assertEquals(inside to null, row.url to row.movedTo)
        }
    }

    // ---- The rules of the server ----

    @Test
    fun `set no limit where a number is 0`() = atWork({
        addForm("form-1")
        describe("""{"max_offline_days":0,"min_app":""}""")
    }) {
        line = noNetwork
        phone.sleep(1000 * DAYS)
        reopen(unlock = true)
        assertEquals(false to false, state.offlineTooLong to state.updateNeeded)
        record()
    }

    @Test
    fun `limit the size of a file`() = atWork({
        addForm("form-1")
        describe("""{"max_file_bytes":1000}""")
    }) {
        val made = draft(files = mapOf("a.jpg" to noise(1000)))
        assertFails(Code.FILE_TOO_LARGE) { vault.addFile(made.id, "b.jpg", noise(1001)) }
    }

    @Test
    fun `may ask for a newer app - no new records then, but what was begun is finished and sent`() = atWork {
        val made = draft()
        assertFalse(state.updateNeeded)
        server.describe("""{"min_app":"0.2.0"}""")
        sync()
        pass(1000)
        assertTrue(state.updateNeeded)
        assertFails(Code.UPDATE_NEEDED) { draft() }
        engine.finalise(made.id)
        draft(corrects = made.id)
        sync()
        assertEquals(1, server.packages.records.size)
        server.describe("""{"min_app":"0.1.0"}""")
        sync()
        pass(1000)
        assertFalse(state.updateNeeded)
        draft()
    }
}
