// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.shortFingerprint
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.FoundSite
import io.github.obhijatra.app.sync.device.Person
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.vault.BAD_PIN
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.with
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Joining a server: from a code to an open store. */
class EnrolTest {
    private fun Field.newLink() = readLink(server.link(server.newCode()))

    @Test
    fun `works with a link, and the person can begin`() = withNewPhone {
        server.addForm("form-1")
        val enrolment = device.enrol(readLink(server.link(server.newCode("account-1", "Rahima Test"))))
        assertEquals("Rahima Test" to "Test Organisation", enrolment.person to enrolment.siteName)
        assertEquals(listOf(enrolment), device.unfinished())

        engine = device.createVault(enrolment.id, GOOD_PIN)
        assertTrue(vault.unlocked.value)
        engine.sendNow()
        assertEquals(listOf("Household visit"), vault.library.forms().map { it.item.name })
        val person = Person(
            id = person,
            name = "Rahima Test",
            siteName = "Test Organisation",
            nameDamaged = false,
            pinLocked = false,
            waitMs = 0,
            triesLeft = null,
            leftover = false,
            refused = "",
            newer = ""
        )
        assertEquals(listOf(person), device.people.value)
        assertEquals(emptyList<Any>(), device.unfinished())
        assertEquals("account-1", server.devices.values.single().account)
    }

    @Test
    fun `does not let a typed code go before the person has compared the fingerprint`() = withNewPhone {
        val typed = readTyped("survey.example.org", server.newCode())
        assertFails(Code.NOT_COMPARED) { device.enrol(typed) }
        assertEquals(emptyList<String>(), server.log)
        val found = device.findSite(typed)
        val fingerprint = server.key.jwk.kid
        val link = typed.copy(fingerprint = fingerprint)
        assertEquals(FoundSite("Test Organisation", server.url, shortFingerprint(fingerprint), link), found)
        assertEquals(listOf("GET /osp/v1/site"), server.log)
        assertEquals(emptyList<Any>(), device.unfinished())
        device.createVault(device.enrol(found.link).id, GOOD_PIN)
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `stops before the code is given away when the server is not the one in the link`() = withNewPhone {
        val link = newLink()
        server.key = TestKey.make()
        assertFails(Code.WRONG_SITE) { device.enrol(link) }
        assertEquals(listOf("GET /osp/v1/site"), server.log)
    }

    @Test
    fun `believes only a description signed by the key in the link`() = withNewPhone {
        val link = newLink()
        val stranger = TestKey.make()
        val recipient = server.identity.recipient
        val claims = json("""{"v":1,"id":"${server.id}","name":"x","url":"x","seal":["$recipient"],"iat":1}""")

        fun JsonObject.of(key: TestKey) = JsonObject(this + ("jwk" to key.jwk.toJson()))
        val faults = listOf(
            Code.WRONG_SITE to sign(Kind.SITE, claims.of(stranger), stranger),
            Code.NOT_SUPPORTED to sign(Kind.SITE, claims.of(server.key), stranger),
            Code.NOT_SUPPORTED to sign(Kind.PAGE, claims.of(server.key), server.key),
            Code.NOT_SUPPORTED to sign(Kind.SITE, claims.of(server.key).with("""{"seal":[]}"""), server.key),
            Code.NOT_SUPPORTED to null
        )
        for ((code, site) in faults) {
            between(at("GET", "/site", always { answer(200, if (site == null) "{}" else """{"site":"$site"}""") }))
            assertFails(code) { device.enrol(link) }
            direct()
        }
        assertEquals(emptyList<String>(), server.log)
        assertEquals(emptyList<Any>(), device.unfinished())
    }

    @Test
    fun `sends the code only sealed, and notices when somebody puts other keys in place of its own`() = withNewPhone {
        val code = server.newCode()
        val link = readLink(server.link(code))
        val seen = mutableListOf<String>()
        // Someone who can open TLS joins with the code of another person, and hands on that answer.
        between { next ->
            val listening: Line = { r ->
                seen += r.body?.let(::text).orEmpty()
                val real = next(r)
                if (r.method != "POST") {
                    real
                } else {
                    val enrolled = parseStrictObject(real.body)["enrolled"].asText().orEmpty()
                    val claims = parseStrictObject(checkNotNull(fromBase64url(enrolled.split('.')[1])))
                    val changed = claims.with("""{"request_kid":"${TestKey.make().jwk.kid}"}""")
                    answer(200, """{"enrolled":"${sign(Kind.ENROLLED, changed, server.key)}"}""")
                }
            }
            listening
        }
        assertFails(Code.WRONG_SITE) { device.enrol(link) }
        assertFalse(code in seen.joinToString())
        assertEquals(emptyList<Any>(), device.unfinished())
        direct()
        val forged = sign(Kind.ENROLLED, json("{}"), TestKey.make())
        between(at("POST", "/enrol", always { answer(200, """{"enrolled":"$forged"}""") }))
        assertFails(Code.WRONG_SITE) { device.enrol(link) }
        // The code was used with these keys, so asking again gives the same device.
        direct()
        device.enrol(link)
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `makes new keys when the server knows the old ones, and seals again when it cannot open`() = withNewPhone {
        val link = newLink()
        for ((status, code) in listOf(409 to Code.KEY_IN_USE, 400 to Code.CANNOT_OPEN)) {
            val signers = mutableSetOf<String?>()
            val refusing = times(2, always { answer(status, """{"code":"${code.key}"}""") })
            between(
                at("POST", "/enrol") { next ->
                    val refused = refusing(next)
                    val watched: Line = { r ->
                        signers += claimedKid(r.headers["Obhijatra-Request"].orEmpty())
                        refused(r)
                    }
                    watched
                }
            )
            // Once more is enough; after that the person hears about it.
            assertFails(code) { device.enrol(link) }
            assertEquals(if (code == Code.KEY_IN_USE) 2 else 1, signers.size)
            direct()
        }
        assertEquals(4, asked("GET /site"))
        device.enrol(link)
        assertEquals(1, server.devices.size)
    }

    @Test
    fun `says when a code is wrong or used, or when there were too many`() = withNewPhone {
        val wrong = readLink(server.link("0000000000"))
        assertFails(Code.CODE_INVALID) { device.enrol(wrong) }

        val link = newLink()
        device.enrol(link)
        test.onNewPhone(server) { assertFails(Code.CODE_INVALID) { device.enrol(link) } }

        val tooMany = answer(429, """{"code":"too_many_attempts"}""", mapOf("Retry-After" to "90"))
        between(at("POST", "/enrol", always { tooMany }))
        assertEquals(90_000L, assertFails(Code.TOO_MANY_ATTEMPTS) { device.enrol(wrong) }.facts.waitMs)
    }

    @Test
    fun `can be tried again with the same code when the answer was lost`() = withNewPhone {
        val link = newLink()
        between(at("POST", "/enrol", times(1, loseAnswer)))
        assertFails(Code.NO_CONNECTION) { device.enrol(link) }
        val first = device.enrol(link)
        assertNotEquals(first.id, device.enrol(newLink()).id)
        assertEquals(2, server.devices.size)
    }

    @Test
    fun `goes on after the app was closed at any step, with one device on the server`() = runTest(timeout = 2.minutes) {
        var step = 0
        var isWhole = false
        while (!isWhole) {
            step++
            onNewPhone {
                server.addForm("form-1")
                val link = newLink()
                var left = step
                killer = { --left == 0 }
                try {
                    device.createVault(device.enrol(link).id, GOOD_PIN)
                    isWhole = !isDead
                } catch (_: Died) {
                    // As it should be.
                }
                die()
                device.start()
                if (device.people.value.isEmpty()) {
                    val begun = device.unfinished().singleOrNull() ?: device.enrol(link)
                    device.createVault(begun.id, GOOD_PIN)
                }
                start(device.people.value.single().id, unlock = true)
                sync()
                assertEquals("step $step", 1, vault.library.forms().size)
                assertEquals("step $step", 1, server.devices.size)
                // Nor did it leave any key behind that nobody needs.
                reopen(unlock = false)
                assertEquals("step $step", 4, phone.keys.names().size)
            }
        }
        assertTrue("$step steps", step > 15)
    }

    @Test
    fun `makes one store when the button is pressed twice`() = withNewPhone {
        val id = device.enrol(newLink()).id
        val made = mutableListOf<Code?>()
        val presses = List(2) {
            test.launch {
                made += try {
                    device.createVault(id, GOOD_PIN).let { null }
                } catch (e: io.github.obhijatra.app.sync.device.DeviceError) {
                    e.code
                }
            }
        }
        presses.forEach { it.join() }
        assertEquals(setOf(null, Code.NOT_FOUND), made.toSet())
        assertEquals(1, device.people.value.size)
    }

    @Test
    fun `refuses a PIN that is too simple, and can be given up`() = withNewPhone {
        val id = device.enrol(newLink()).id
        assertFails(Code.PIN_TOO_SHORT) { device.createVault(id, "1234") }
        assertFails(Code.PIN_TOO_SIMPLE) { device.createVault(id, "123456") }
        device.cancelEnrolment(id)
        assertFails(Code.NOT_FOUND) { device.createVault(id, GOOD_PIN) }
    }

    @Test
    fun `says when there is no connection, or a login page answers`() = withNewPhone {
        val link = newLink()
        line = noNetwork
        assertFails(Code.NO_CONNECTION) { device.enrol(link) }
        line = { answer(200, "<html>Please sign in</html>") }
        assertFails(Code.NOT_SUPPORTED) { device.enrol(link) }
        line = { awaitCancellation() }
        val start = phone.now()
        assertFails(Code.NO_CONNECTION) { device.enrol(link) }
        assertEquals(30_000L, phone.now() - start)
    }

    @Test
    fun `shows how long somebody has to wait after wrong PINs, and when it is over`() = atWork {
        vault.lock()
        repeat(4) { assertFails(Code.WRONG_PIN) { vault.unlock(BAD_PIN) } }
        quiet()
        assertEquals(30_000L, device.people.value.single().waitMs)
        pass(30_000)
        assertEquals(0L, device.people.value.single().waitMs)
        vault.unlock(GOOD_PIN)
    }
}
