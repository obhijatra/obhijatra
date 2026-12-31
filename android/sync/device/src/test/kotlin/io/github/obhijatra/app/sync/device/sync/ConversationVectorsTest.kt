// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.sha256Base64url
import io.github.obhijatra.app.core.crypto.signedHash
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.verify
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.every
import io.github.obhijatra.app.sync.device.obj
import io.github.obhijatra.app.sync.device.objects
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.str
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vectors
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Whole conversations from the contracts: what a server says in osp.json, and what the browser app sends in
 * web.json. This app must believe the same and send the same.
 */
class ConversationVectorsTest {
    // ---- osp.json: which answers count ----

    private val osp by lazy { vectors("osp.json") }

    /** The phone that this conversation was held with. */
    private val phone by lazy {
        PersonRow(
            id = "person",
            site = osp.str("site"),
            url = "https://survey.example.org",
            firstUrl = "",
            announced = "",
            siteKeys = listOf(checkNotNull(Jwk.of(osp.obj("keys").obj("site")))),
            seal = emptyList(),
            siteIat = 0,
            device = osp.str("device"),
            account = osp.str("account"),
            requestKey = "",
            recordKey = null,
            order = 0,
            createdAt = 0
        )
    }

    @Test
    fun `believes the page that the site made for this request, and no other`() {
        fun believe(v: JsonObject) = believePage(phone, v.str("j"), v.str("header"), v.str("body").utf8())
        val page = osp.obj("page")
        assertTrue(believe(page).page.items.isNotEmpty())
        every(osp.objects("bad_pages"), atLeast = 7) { v ->
            runBlocking { assertFails(Code.BAD_PAGE) { believe(v) } }
        }
    }

    @Test
    fun `believes a receipt for exactly the package that it sent, and no other`() {
        val sent = osp.objects("packages").first { it.str("name") == "with a file" }
        val id = sent.obj("payload").str("package")
        val hash = signedHash(sent.str("manifest"))
        assertEquals(sent.str("sha256"), hash)

        fun believe(v: JsonObject) = believeReceipt(phone, id, hash, v.str("message"))
        val statuses = osp.objects("receipts").mapNotNull { believe(it)?.status }
        assertEquals(setOf("accepted", "duplicate", "quarantined", "rejected"), statuses.toSet())
        every(osp.objects("bad_receipts"), atLeast = 10) { assertNull(believe(it)) }
    }

    // ---- web.json: what is sent ----

    private val web by lazy { vectors("web.json") }

    private fun webKey(name: String) = checkNotNull(Jwk.of(web.obj("device").obj(name)))

    private fun JsonObject.bytes(): ByteArray =
        this["body"].asText()?.utf8() ?: this["body_base64url"].asText()?.let(::fromBase64url) ?: ByteArray(0)

    private fun openEnrolment(body: ByteArray, site: TestIdentity): JsonObject {
        val sealed = checkNotNull(fromBase64url(parseStrictObject(body).str("sealed")))
        return parseStrictObject(site.open(sealed))
    }

    @Test
    fun `requests of the browser app are signed as this one expects`() {
        every(web.objects("requests"), atLeast = 6) { r ->
            val signed = r.obj("headers").str("obhijatra-request")
            val claims = checkNotNull(verify(signed, Kind.REQUEST, webKey("request_jwk")))
            assertEquals(web.obj("site").str("id"), claims.str("s"))
            assertEquals(r.str("method") to r.str("path"), claims.str("m") to claims.str("u"))
            assertTrue(Regex("[A-Za-z0-9_-]{22}").matches(claims.str("j")))
            assertNotNull(claims["t"].asWhole())
            val body = r.bytes()
            assertEquals(if (body.isEmpty()) null else sha256Base64url(body), claims["b"].asText())
        }
        val body = web.objects("requests").first { it.str("name") == "enrol" }.bytes()
        assertFalse(web.obj("device").str("code") in text(body))
        val identity = TestIdentity.of(web.obj("site").str("identity"))
        assertEquals(web.obj("enrolment"), openEnrolment(body, identity))
        val enrolment = verify(web.obj("enrolment").str("enrolment"), Kind.ENROL, webKey("record_jwk"))
        assertEquals(webKey("request_jwk").kid, enrolment?.str("request_kid"))
    }

    @Test
    fun `packages of the browser app can be opened with the same steps`() {
        val identity = TestIdentity.of(web.obj("site").str("identity"))
        val packages = web.objects("packages")
        var before = ""
        for (p in packages) {
            val payload = checkNotNull(verify(p.str("manifest"), Kind.PACKAGE, webKey("record_jwk")))
            assertEquals(p.obj("payload"), payload)
            assertEquals(before, payload.str("prev"))
            before = signedHash(p.str("manifest"))
            val sealed = (listOf(p["content"]) + p.getValue("sealed_files") as JsonArray)
                .map { checkNotNull(fromBase64url(it.asText().orEmpty())) }.associateBy { sha256(it) }
            val record = openPackage(payload, identity) { sealed.getValue(it) }
            assertEquals(p.str("xml"), record.xml)
            val files = p.objects("files")
            assertEquals(files.map { it["from"].asText() }, record.files.map { it.from })
            val sent = record.files.filter { it.from == null }.map { text(it.bytes) }
            assertEquals(files.filter { it["from"] == null }.map { it.str("text") }, sent)
        }
        assertEquals(2, packages.size)
    }

    @Test
    fun `this app sends the same as the browser app`() = withNewPhone {
        val sent = mutableListOf<HttpRequest>()
        server.addForm(FORM, """{"version_id":"$VERSION"}""")
        between { next ->
            { r ->
                sent += r
                next(r)
            }
        }
        join()
        val listening = line
        line = noNetwork
        val files = mapOf("photo.jpg" to "a made-up photo".utf8(), "ছবি.jpg" to ByteArray(0))
        val first = record(FORM, VERSION, files) { xml("রহিমা &amp; Karim", it) }
        line = listening
        sync()
        line = noNetwork
        val again = mapOf("ছবি.jpg" to "taken again".utf8())
        record(FORM, VERSION, again, corrects = first.id) { xml("রহিমা &amp; Selim", it, first.instance) }
        line = listening
        sync()

        val requests = sent.groupBy { nameOf(it) }.mapValues { (_, all) -> all.first() }
        for (r in web.objects("requests")) {
            val name = r.str("name")
            val mine = checkNotNull(requests[name]) { "no request like $name" }
            assertEquals(name, r.obj("headers").keys, mine.headers.keys.map { it.lowercase() }.toSet())
            val body = r["body"].asText() ?: continue
            // A phone knows how much room it has; a browser does not say.
            val sends = JsonObject(parseStrictObject(checkNotNull(mine.body)) - "free_bytes")
            assertEquals(name, shape(json(body)), shape(sends))
        }
        val enrol = openEnrolment(checkNotNull(requests.getValue("enrol").body), server.identity)
        assertEquals(shape(web.obj("enrolment")), shape(enrol))
        for ((theirs, mine) in web.objects("packages").zip(server.packages.manifests())) {
            assertEquals(shape(theirs.obj("payload")), shape(mine))
            val record = checkNotNull(server.packages.records[mine.instance])
            assertEquals(withoutInstance(theirs.str("xml")), withoutInstance(record.xml))
            val files = theirs.objects("files").map { listOf(it.str("name"), it.str("type"), it.str("text")) }
            assertEquals(files, record.files.map { listOf(it.name, it.type, text(it.bytes)) })
            assertEquals(theirs.objects("files").map { "from" in it }, record.files.map { it.from != null })
        }
        assertEquals(2, server.packages.manifests().size)
    }

    private fun nameOf(r: HttpRequest) =
        if (r.method == "PATCH") "piece" else r.url.substringAfter("/osp/v1/").split('/', '?').first()

    /** A record as the form engine writes it. */
    private fun xml(name: String, instance: String, replaces: String? = null) =
        """<data xmlns:orx="http://openrosa.org/xforms" id="household" version="2026122601"><name>$name</name>""" +
            "<photo>photo.jpg</photo><second>ছবি.jpg</second><orx:meta>" +
            "<orx:instanceID>$instance</orx:instanceID>" +
            (replaces?.let { "<orx:deprecatedID>$it</orx:deprecatedID>" } ?: "") + "</orx:meta></data>"

    private fun withoutInstance(xml: String) = xml.replace(Regex("uuid:[0-9a-f-]{36}"), "uuid:...")

    /** The names in a value at every level, whatever their values are. */
    private fun shape(v: JsonElement): JsonElement = when (v) {
        is JsonObject -> JsonObject(v.mapValues { shape(it.value) })
        is JsonArray -> JsonArray(v.map(::shape))
        is JsonNull -> v
        is JsonPrimitive -> JsonPrimitive(if (v.isString) "text" else "number")
    }

    private companion object {
        const val FORM = "7b0e4c1a-93d5-4f0c-8a56-2f1f6b1d9e01"
        const val VERSION = "7b0e4c1a-93d5-4f0c-8a56-2f1f6b1d9e02"
    }
}
