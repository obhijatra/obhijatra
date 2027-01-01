// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.NewKey
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.assertFails
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val HIS = "https://192.168.1.66"

/**
 * A code for a site that this phone knows, from a server with a key that nobody has announced there
 * (contracts/osp-v1.md, section 3, step 1). RealOfficeTest has the same with real certificates.
 */
class NewKeyTest {
    private fun Field.newLink() = readLink(server.link(server.newCode()))

    /** Somebody else in the same office, whose server says that it is the site this phone has joined. */
    private fun Field.impostor(site: String = server.id): MadeUpServer {
        val his = MadeUpServer(phone::now, id = site)
        his.isInOffice("his own", HIS)
        line = { r -> if (r.url.startsWith(HIS)) his.handle(r) else server.handle(r) }
        shows = { url -> if (url.startsWith(HIS)) "his own" else "first" }
        return his
    }

    private fun MadeUpServer.newLink() = readLink(link(newCode()))

    /** Every byte that this phone keeps, and the names of its keys. */
    private fun Field.everything(): Map<String, String> {
        val files = phone.folder.walk().filter { it.isFile }.associate { it.name to sha256(it.readBytes()) }
        return files + phone.keys.names().associateWith { "a key" }
    }

    // ---- When it asks ----

    @Test
    fun `is a question before anything has changed here, for a link and for a typed code`() = inTheOffice {
        join()
        val made = record()
        sync()
        val his = impostor()
        val before = everything()
        for (link in listOf(his.newLink(), readTyped("192.168.1.66", his.newCode()))) {
            val found = device.findSite(link)
            assertEquals(NewKey(server.id, his.key.jwk.kid, "Test Organisation"), found.newKey)
            assertFails(Code.NEW_KEY) { device.enrol(found.link) }
        }
        assertEquals(before, everything())
        assertEquals(emptyList<Any>(), device.unfinished())
        // He was asked who he is, and nothing else.
        assertEquals(setOf("GET /osp/v1/site"), his.log.toSet())
        val next = record()
        assertNull(sync().error)
        assertEquals(setOf(made.instance, next.instance), server.packages.records.keys.toSet())
    }

    @Test
    fun `is no question when the key is the one that counts, or one that was announced`() = inTheOffice {
        join()
        assertNull(device.findSite(newLink()).newKey)
        join()
        pass(MINUTES)
        val next = TestKey.make()
        server.nextKey = next
        server.describe()
        sync()
        // Codes that are made now have the new key already.
        server.key = next
        server.nextKey = null
        assertNull(device.findSite(newLink()).newKey)
        join()
        assertEquals(listOf(next.jwk), row().office.keys)
    }

    /** It was announced, and this phone was away. It cannot tell that from a thief. */
    @Test
    fun `is a question when this phone has missed the announcement`() = inTheOffice {
        val account = uuid()
        join(account)
        server.key = TestKey.make()
        for (who in listOf(account, uuid())) {
            val link = readLink(server.link(server.newCode(who)))
            assertEquals(server.key.jwk.kid, device.findSite(link).newKey?.fingerprint)
            assertFails(Code.NEW_KEY) { device.enrol(link) }
        }
    }

    @Test
    fun `is a question also while the only enrolment there lacks its PIN`() = inTheOffice {
        device.start()
        device.enrol(newLink())
        val his = impostor()
        val before = everything()
        val link = his.newLink()
        assertEquals("Test Organisation", device.findSite(link).newKey?.knownAs)
        assertFails(Code.NEW_KEY) { device.enrol(link) }
        assertEquals(before, everything())
        assertEquals(1, device.unfinished().size)
    }

    /** Behind a locked screen, or for what is left of a store that was wiped. */
    @Test
    fun `names the address while the name of the site cannot be read`() = inTheOffice {
        join()
        val link = impostor().newLink()
        close()
        wake()
        phone.keys.fault = { if (it == "phone/names") throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE) }
        assertEquals(OFFICE, device.findSite(link).newKey?.knownAs)
    }

    @Test
    fun `is no question for a site that this phone does not know`() = inTheOffice {
        join()
        val other = impostor(site = uuid())
        assertNull(device.findSite(other.newLink()).newKey)
        device.enrol(other.newLink())
        assertEquals(listOf(server.key.jwk), row().office.keys)
    }

    // ---- The answer ----

    @Test
    fun `counts for everybody at the site after a yes`() = inTheOffice {
        join(name = "First")
        val first = person
        line = noNetwork
        val made = record()
        direct()
        val stolen = server.key
        server.key = TestKey.make()
        server.isInOffice("second")
        shows = { "second" }
        sync()
        assertEquals(0, server.packages.records.size)

        join(name = "Second", withNewKey = true)
        for (who in listOf(first, person)) {
            assertEquals(listOf(server.key.jwk), row(who).office.keys)
            assertEquals(listOf("second"), row(who).office.authorities)
        }
        start(first, unlock = true)
        sync()
        assertTrue(made.instance in server.packages.records)
        // For the next one it is the key that counts there. The one before would be a new one now.
        assertNull(device.findSite(newLink()).newKey)
        server.key = stolen
        assertEquals(stolen.jwk.kid, device.findSite(newLink()).newKey?.fingerprint)
        assertFails(Code.NEW_KEY) { device.enrol(newLink()) }
    }

    /** docs/security/limits.md tells offices to do this on a phone that has believed somebody else. */
    @Test
    fun `gives the real office its place back with a new code`() = inTheOffice {
        join(name = "First")
        val first = person
        val link = impostor().newLink()
        device.createVault(device.enrol(link, device.findSite(link).newKey).id, GOOD_PIN)
        val made = record()
        assertEquals(Code.CERTIFICATE_UNKNOWN, sync().error)
        join(name = "Second", withNewKey = true)
        start(first, unlock = true)
        assertNull(sync().error)
        assertTrue(made.instance in server.packages.records)
    }

    /** Somebody thinks better of it, or hears only now from the office that it has no new key. */
    @Test
    fun `counts for nobody else when the person gives up before there is a PIN`() = inTheOffice {
        join()
        val before = row().office
        val link = impostor().newLink()
        val place = device.enrol(link, device.findSite(link).newKey)
        assertEquals(before, row().office)
        assertNull(device.findSite(newLink()).newKey)
        device.cancelEnrolment(place.id)
        assertEquals(before, row().office)
        val made = record()
        assertNull(sync().error)
        assertTrue(made.instance in server.packages.records)
    }

    /** The false code came before the phone knew the office, so nobody was asked. Neither has a PIN yet. */
    @Test
    fun `counts for the newest code, whichever of them gets its PIN first`() {
        for (isFalseFirst in listOf(true, false)) {
            inTheOffice {
                device.start()
                val wrong = device.enrol(impostor().newLink())
                val link = newLink()
                val right = device.enrol(link, checkNotNull(device.findSite(link).newKey))
                assertNull(device.findSite(newLink()).newKey)
                val engines = (if (isFalseFirst) listOf(wrong, right) else listOf(right, wrong))
                    .associateWith { device.createVault(it.id, GOOD_PIN) }
                engine = engines.getValue(right)
                for (who in engines.values.map { it.vault.person }) {
                    assertEquals(listOf(server.key.jwk), row(who).office.keys)
                    assertEquals(listOf("first"), row(who).office.authorities)
                }
                assertNull(sync().error)
                record()
                assertNull(sync().error)
                assertEquals(1, server.packages.records.size)
            }
        }
    }

    /**
     * He was there before the office, so a second code of his needs no question until the office has its place. Nobody
     * has said yes to him in place of the office.
     */
    @Test
    fun `counts only in place of the key about which somebody was asked`() = inTheOffice {
        device.start()
        val his = impostor()
        device.createVault(device.enrol(his.newLink()).id, GOOD_PIN)
        val link = newLink()
        val right = device.enrol(link, checkNotNull(device.findSite(link).newKey))
        val wrong = device.enrol(his.newLink())
        engine = device.createVault(right.id, GOOD_PIN)
        device.createVault(wrong.id, GOOD_PIN)
        for (row in vault.registry.people()) {
            assertEquals(listOf(server.key.jwk), row.office.keys)
            assertEquals(listOf("first"), row.office.authorities)
        }
        assertEquals(emptyList<Any>(), row().laterKeys)
        assertNull(sync().error)
    }

    /** Nobody has asked the person whether he may sign for the records of the others, and he gets no PIN before them. */
    @Test
    fun `gives somebody whose code came before the real one no say about the others`() = inTheOffice {
        device.start()
        val his = impostor()
        val wrong = device.enrol(his.newLink())
        val link = newLink()
        engine = device.createVault(device.enrol(link, device.findSite(link).newKey).id, GOOD_PIN)
        val right = person
        engine = device.createVault(wrong.id, GOOD_PIN)
        assertEquals(emptyList<Any>(), row(right).laterKeys)
        // Nor when he says that his own key will be followed by that of the office, which anybody can read.
        his.nextKey = server.key
        his.describe()
        shows = { "first" }
        assertNull(sync().error)
        assertEquals(listOf(his.key.jwk, server.key.jwk), row().siteKeys)
        assertEquals(emptyList<Any>(), row(right).laterKeys)
    }

    @Test
    fun `is a yes to one key at one site and to no other`() = inTheOffice {
        join()
        val his = impostor()
        val newKey = checkNotNull(device.findSite(his.newLink()).newKey)
        val before = everything()
        for (other in listOf(newKey.copy(site = uuid()), newKey.copy(fingerprint = server.key.jwk.kid))) {
            assertFails(Code.NEW_KEY) { device.enrol(his.newLink(), other) }
        }
        his.key = TestKey.make()
        assertFails(Code.NEW_KEY) { device.enrol(his.newLink(), newKey) }
        assertEquals(before, everything())
        assertTrue(his.log.none { it.startsWith("POST") })
    }

    /** At first he says that he is a site of his own, which needs no question. */
    @Test
    fun `is asked however late he gives himself the name of this site`() {
        for (late in 1..2) {
            inTheOffice {
                join()
                val before = row().office
                val own = impostor(site = uuid())
                val his = MadeUpServer(phone::now, HIS, server.id).apply {
                    key = own.key
                    tls = own.tls
                }
                var left = late
                line = { r ->
                    when {
                        !r.url.startsWith(HIS) -> server.handle(r)

                        // So often he has said over a connection that was checked who he is.
                        r.method == "GET" && r.url.endsWith("/site") && r.office.certificates.isNotEmpty() ->
                            (if (left-- > 0) own else his).handle(r)

                        // "These keys belong to somebody already": the phone begins anew.
                        r.method == "POST" -> answer(409, """{"code":"key_in_use"}""")

                        else -> own.handle(r)
                    }
                }
                val found = device.findSite(readTyped("192.168.1.66", own.newCode()))
                assertNull(found.newKey)
                assertFails(Code.NEW_KEY) { device.enrol(found.link) }
                assertEquals(before, row().office)
                assertEquals(emptyList<Any>(), device.unfinished())
            }
        }
    }

    @Test
    fun `changes nothing when the app dies at the question or anywhere before it`() = inTheOffice {
        join()
        val who = person
        val his = impostor()
        val link = his.newLink()
        close()
        val before = everything()
        var steps = 0
        var isAsked = false
        while (!isAsked) {
            var left = ++steps
            wake()
            killer = { --left == 0 }
            try {
                assertEquals(server.id, device.findSite(link).newKey?.site)
                assertFails(Code.NEW_KEY) { device.enrol(link) }
                isAsked = true
            } catch (_: Died) {
                // As it should be.
            }
            die()
            close()
            assertEquals("step $steps", before, everything())
        }
        assertTrue("$steps steps", steps > 5)
        assertTrue(his.log.all { it == "GET /osp/v1/site" })
        wake()
        start(who, unlock = true)
        record()
        assertNull(sync().error)
        assertEquals(1, server.packages.records.size)
    }
}
