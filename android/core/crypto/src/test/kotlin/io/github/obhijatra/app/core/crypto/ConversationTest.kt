// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * What a server (osp.json) and the web app (web.json) really send: signatures, hashes and sealed files. What
 * the messages mean, and which good signatures prove nothing, is for the tests of sync/device.
 */
class ConversationTest {
    private val names = listOf("site", "request", "record", "other")

    private fun key(v: JsonObject, name: String) = checkNotNull(Jwk.of(v.obj("keys")[name]))

    private fun open(identity: String, sealed: String) = text(openSealed(identity, checkNotNull(fromBase64url(sealed))))

    @Test
    fun keysHaveTheThumbprintsTheServerSays() {
        val v = vectors("osp.json")
        for (name in names) assertEquals(v.obj("keys").obj(name).str("kid"), key(v, name).kid)
    }

    @Test
    fun aServerSaysWhoItIs() {
        val v = vectors("osp.json")
        val read = verifySelfSigned(v.str("descriptor"), Kind.SITE)
        assertEquals(key(v, "site"), read?.key)
        assertEquals(v.str("site"), read?.payload?.str("id"))
        assertTrue(texts(read?.payload?.get("seal")).all(::isRecipient))
    }

    @Test
    fun hashesOfSignedMessagesAreTheServers() {
        every(vectors("osp.json").all("hashes"), 4) { assertEquals(it.str("sha256"), signedHash(it.str("message"))) }
    }

    @Test
    fun signedRequestsNameTheirBody() {
        val v = vectors("osp.json")
        every(v.all("requests") + v.obj("enrolment").obj("request"), 3) { r ->
            val claims = checkNotNull(verify(r.str("message"), Kind.REQUEST, key(v, "request")))
            val said = listOf("s", "m", "u", "n", "j").map(claims::str)
            assertEquals(listOf(v.str("site")) + listOf("method", "url", "nonce", "j").map(r::str), said)
            assertEquals(r["time"].asWhole(), claims["t"].asWhole())
            assertEquals(r["body"].asText()?.let(::sha256Base64url), claims["b"].asText())
        }
    }

    @Test
    fun theSealedEnrolmentOpensAndIsSignedByTheRecordKey() {
        val v = vectors("osp.json")
        val enrolment = v.obj("enrolment")
        val body = json(enrolment.obj("request").str("body"))
        val plain = open(v.obj("keys").str("seal_identity"), body.str("sealed"))
        assertEquals(enrolment.str("plain"), plain)
        val signed = verify(json(plain).str("enrolment"), Kind.ENROL, key(v, "record"))
        assertEquals(key(v, "record"), Jwk.of(signed?.get("record_jwk")))
        assertEquals(enrolment.str("code"), signed?.str("code"))
        assertNotNull(verify(enrolment.str("answer"), Kind.ENROLLED, key(v, "site")))
    }

    @Test
    fun aPageHasTheHashThatWasSigned() {
        val v = vectors("osp.json")
        val page = v.obj("page")
        val proof = verify(page.str("header"), Kind.PAGE, key(v, "site"))
        assertEquals(sha256(page.str("body")), proof?.str("sha256"))
        assertEquals(page.str("j"), proof?.str("j"))
        assertEquals(v.str("site"), parseStrictObject(page.str("body")).str("site"))
    }

    @Test
    fun packagesOpenAsAReaderMustFindThem() {
        val v = vectors("osp.json")
        val identity = v.obj("keys").str("seal_identity")
        every(v.all("packages"), 3) { p ->
            val payload = p.obj("payload")
            assertEquals(payload, verify(p.str("manifest"), Kind.PACKAGE, key(v, "record")))
            assertEquals(p.str("sha256"), signedHash(p.str("manifest")))
            val content = open(identity, p.obj("sealed").str(payload.obj("content").str("sha256")))
            assertEquals(p.str("content"), content)
            val read = checkNotNull(readContent(content, digests(payload)))
            assertTrue(payload.str("instance") in read.instance)
            for (file in read.files) {
                val blob = file.blob
                if (blob == null) {
                    assertEquals(payload.str("replaces"), file.from)
                } else {
                    assertEquals(file.sha256, sha256(open(identity, p.obj("sealed").str(blob))))
                }
            }
        }
    }

    @Test
    fun receiptsAreSignedByTheSite() {
        val v = vectors("osp.json")
        every(v.all("receipts"), 5) { r ->
            val receipt = verifyAny(r.str("message"), Kind.RECEIPT, names.map { key(v, it) })
            assertEquals(key(v, "site"), receipt?.key)
            assertEquals(v.all("packages")[1].str("sha256"), receipt?.payload?.str("manifest"))
        }
    }

    @Test
    fun whatTheWebAppSendsIsSignedAndSealedTheSameWay() {
        val v = vectors("web.json")
        val site = v.obj("site")
        val device = v.obj("device")
        assertEquals(site.str("fingerprint"), Jwk.of(site["jwk"])?.kid)
        val requestKey = checkNotNull(Jwk.of(device["request_jwk"]))
        every(v.all("requests"), 6) { r ->
            val claims = checkNotNull(verify(r.obj("headers").str("obhijatra-request"), Kind.REQUEST, requestKey))
            val body = r["body"].asText()?.utf8() ?: r["body_base64url"].asText()?.let(::fromBase64url)
            assertEquals(body?.let(::sha256Base64url), claims["b"].asText())
            assertEquals(r.str("path"), claims.str("u"))
        }
        val enrol = json(v.all("requests").first { it.str("name") == "enrol" }.str("body"))
        assertEquals(v["enrolment"], json(open(site.str("identity"), enrol.str("sealed"))))
        checkWebPackages(v, checkNotNull(Jwk.of(device["record_jwk"])), site.str("identity"))
    }

    private fun checkWebPackages(v: JsonObject, recordKey: Jwk, identity: String) {
        var previous = ""
        val packages = v.all("packages")
        assertEquals(2, packages.size)
        for (p in packages) {
            val payload = checkNotNull(verify(p.str("manifest"), Kind.PACKAGE, recordKey))
            assertEquals(p["payload"], payload)
            assertEquals(previous, payload.str("prev"))
            previous = signedHash(p.str("manifest"))
            val sealed = (texts(p["sealed_files"]) + p.str("content")).associateBy { sha256(fromBase64url(it)!!) }
            val content = open(identity, sealed.getValue(payload.obj("content").str("sha256")))
            val read = checkNotNull(readContent(content, digests(payload)))
            assertEquals(p.str("xml"), read.instance)
            val sent = read.files.filter { it.blob != null }.map { open(identity, sealed.getValue(it.blob!!)) }
            assertEquals(p.all("files").filter { it["from"].asText() == null }.map { it.str("text") }, sent)
        }
    }

    private fun digests(payload: JsonObject) =
        payload.all("files").map { Digest(it.str("sha256"), checkNotNull(it["size"].asWhole())) }
}
