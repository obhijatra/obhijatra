// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Test

class SignedMessagesTest {
    private val mine = TestKey.make()
    private val payload = json("""{"v":1,"name":"রহিমা"}""")

    private fun kindOf(v: JsonObject) = Kind.valueOf(v.str("kind").uppercase())

    @Test
    fun acceptsTheGoodVectors() {
        val v = vectors("jws.json")
        val key = checkNotNull(Jwk.of(v["jwk"]))
        every(v.all("good"), 7) { assertEquals(it["payload"], verify(it.str("message"), kindOf(v), key)) }
    }

    @Test
    fun refusesTheBadVectors() {
        val v = vectors("jws.json")
        every(v.all("bad"), 34) { bad ->
            // A key that this app would not even take in is refused with everything it signed.
            val key = Jwk.of(bad["jwk"] ?: v["jwk"])
            assertRefused(key?.let { verify(bad.str("message"), kindOf(v), it) })
        }
    }

    @Test
    fun knowsTheKeyOfTheVectorsByItsThumbprint() {
        val v = vectors("jws.json")
        val header = v.all("good").first().str("message").substringBefore('.')
        val kid = parseStrictObject(checkNotNull(fromBase64url(header))).str("kid")
        assertEquals(kid, Jwk.of(v["jwk"])?.kid)
    }

    @Test
    fun aMessageIsGoodForItsKindAndKeyOnly() {
        for (kind in Kind.entries) {
            val message = sign(kind, payload, mine)
            for (other in Kind.entries) assertEquals(payload.takeIf { kind == other }, verify(message, other, mine.jwk))
            assertNull(verify(message, kind, TestKey.make().jwk))
        }
    }

    @Test
    fun writesTheHeaderAsTheContractShowsIt() {
        val (header, body, signature) = sign(Kind.PACKAGE, payload, mine).split('.').map { fromBase64url(it)!! }
        assertEquals("""{"alg":"ES256","kid":"${mine.jwk.kid}","typ":"obhijatra-package+jws"}""", text(header))
        assertEquals("""{"v":1,"name":"রহিমা"}""", text(body))
        assertEquals(64, signature.size)
    }

    @Test
    fun aPayloadWithHalfACharacterIsStillAMessage() {
        val message = sign(Kind.PACKAGE, buildJsonObject { put("name", "a\ud83d") }, mine)
        assertEquals("a\ufffd", verify(message, Kind.PACKAGE, mine.jwk)?.str("name"))
    }

    @Test
    fun everyChangedCharacterIsNoticed() {
        val message = sign(Kind.PAGE, payload, mine)
        for (at in message.indices) {
            val changed = message.replaceRange(at, at + 1, if (message[at] == 'A') "B" else "A")
            assertNull("at $at", verify(changed, Kind.PAGE, mine.jwk))
            assertNull("until $at", verify(message.take(at), Kind.PAGE, mine.jwk))
        }
    }

    @Test
    fun refusesHeadersThatAreNotExactlyTheThreeFields() {
        val kid = mine.jwk.kid
        val body = """{"v":1}"""
        val good = """{"typ":"obhijatra-page+jws","kid":"$kid","alg":"ES256"}"""
        assertEquals(json(body), verify(mine.signRaw(good, body), Kind.PAGE, mine.jwk))
        val wrong = listOf(
            """{"alg":"ES256","typ":"obhijatra-page+jws"}""",
            """{"alg":"ES256","kid":"$kid","typ":"obhijatra-page+jws","cty":"x"}""",
            """{"alg":"ES256","kid":"$kid","kid":"$kid","typ":"obhijatra-page+jws"}""",
            """{"alg":"none","kid":"$kid","typ":"obhijatra-page+jws"}""",
            """{"alg":["ES256"],"kid":"$kid","typ":"obhijatra-page+jws"}""",
            """{"alg":"ES256","kid":"$kid","typ":"obhijatra-PAGE+jws"}""",
            """{"alg":"ES256","kid":null,"typ":"obhijatra-page+jws"}""",
            "$good ."
        )
        for (header in wrong) assertNull(header, verify(mine.signRaw(header, body), Kind.PAGE, mine.jwk))
    }

    @Test
    fun refusesPayloadsThatAreNotStrictJson() {
        val header = """{"alg":"ES256","kid":"${mine.jwk.kid}","typ":"obhijatra-page+jws"}"""
        for (body in listOf("", "[]", "5", "{} ", "{}{}", """{"a":1,"a":1}""", """{"a":"\ud83d"}""", "{a:1}")) {
            val read = verify(mine.signRaw(header, body), Kind.PAGE, mine.jwk)
            assertEquals(body, if (body == "{} ") JsonObject(emptyMap()) else null, read)
        }
    }

    @Test
    fun refusesAMessageThatIsTooLarge() {
        fun ofSize(filling: Int) = sign(Kind.PAGE, buildJsonObject { put("a", "x".repeat(filling)) }, mine)
        val empty = ofSize(0).length
        val largest = ofSize((MAX_SIGNED - empty) / 4 * 3)
        assertNotNull(verify(largest, Kind.PAGE, mine.jwk))
        assertNull(verify(ofSize((MAX_SIGNED - empty) / 4 * 3 + 8), Kind.PAGE, mine.jwk))
    }

    @Test
    fun aHashDoesNotDependOnTheSignature() {
        val (a, b) = List(2) { sign(Kind.PACKAGE, payload, mine) }
        assertNotEquals(a, b)
        assertEquals(signedHash(a), signedHash(b))
        assertEquals(sha256(a.split('.').take(2).joinToString(".")), signedHash(a))
        assertNotEquals(signedHash(a), signedHash(sign(Kind.PACKAGE, json("""{"v":2}"""), mine)))
    }

    @Test
    fun saysWhichOfSeveralKeysSigned() {
        val (old, new, foreign) = List(3) { TestKey.make() }
        val keys = listOf(old.jwk, new.jwk)
        for (key in listOf(old, new)) {
            val read = verifyAny(sign(Kind.RECEIPT, payload, key), Kind.RECEIPT, keys)
            assertEquals(payload to key.jwk, read?.let { it.payload to it.key })
        }
        assertNull(verifyAny(sign(Kind.RECEIPT, payload, foreign), Kind.RECEIPT, keys))
        assertNull(verifyAny(sign(Kind.RECEIPT, payload, old), Kind.RECEIPT, emptyList()))
        assertNull(verifyAny("nonsense", Kind.RECEIPT, keys))
    }

    @Test
    fun opensAMessageThatCarriesItsOwnKeyOnlyIfThatKeySignedIt() {
        fun site(jwk: JsonObject?) = buildJsonObject {
            put("v", 1)
            jwk?.let { put("jwk", it) }
        }
        val own = verifySelfSigned(sign(Kind.SITE, site(mine.jwk.toJson()), mine), Kind.SITE)
        assertEquals(mine.jwk, own?.key)
        assertEquals(site(mine.jwk.toJson()), own?.payload)
        assertNull(verifySelfSigned(sign(Kind.SITE, site(TestKey.make().jwk.toJson()), mine), Kind.SITE))
        assertNull(verifySelfSigned(sign(Kind.SITE, site(null), mine), Kind.SITE))
        assertNull(verifySelfSigned(sign(Kind.PAGE, site(mine.jwk.toJson()), mine), Kind.SITE))
        assertNull(verifySelfSigned("nonsense", Kind.SITE))
        assertNull(verifySelfSigned("..", Kind.SITE))
    }

    @Test
    fun takesInOnlyP256KeysAndNeverTheirPrivatePart() {
        val good = mine.jwk.toJson()
        assertEquals(mine.jwk, Jwk.of(good))
        assertEquals(good, Jwk.of(JsonObject(good + ("d" to JsonPrimitive("secret"))))?.toJson())

        fun with(name: String, value: JsonPrimitive) = JsonObject(good + (name to value))
        val wrong = listOf(
            null,
            JsonNull,
            JsonObject(emptyMap()),
            with("crv", JsonPrimitive("P-384")),
            with("kty", JsonPrimitive("RSA")),
            with("x", JsonPrimitive("AAAA")),
            with("y", JsonPrimitive(5)),
            with("x", JsonPrimitive(mine.jwk.x + "=")),
            with("x", JsonPrimitive(mine.jwk.x + "\n")),
            with("y", JsonPrimitive(base64url(ByteArray(32) { 1 }))),
            JsonObject(good - "y")
        )
        for (key in wrong) assertNull(key.toString(), Jwk.of(key))
    }

    @Test
    fun aKeyThatIsNotOnTheCurveDoesNotSign() {
        val broken = object : SigningKey by mine {
            override val y = ByteArray(32) { 1 }
        }
        assertThrows(IllegalStateException::class.java) { sign(Kind.PAGE, payload, broken) }
        val short = object : SigningKey by mine {
            override fun sign(message: ByteArray) = ByteArray(63)
        }
        assertThrows(IllegalStateException::class.java) { sign(Kind.PAGE, payload, short) }
    }
}
