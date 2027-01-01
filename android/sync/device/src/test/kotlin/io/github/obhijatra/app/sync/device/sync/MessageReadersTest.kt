// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Digest
import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.verify
import io.github.obhijatra.app.core.crypto.verifySelfSigned
import io.github.obhijatra.app.sync.device.every
import io.github.obhijatra.app.sync.device.obj
import io.github.obhijatra.app.sync.device.objects
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.str
import io.github.obhijatra.app.sync.device.vectors
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val HASH = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

class MessageReadersTest {
    private fun json(text: String): JsonObject = parseStrictObject(text)

    // ---- One conversation as the server writes it down ----

    private val osp by lazy { vectors("osp.json") }

    private fun key(name: String) = checkNotNull(Jwk.of(osp.obj("keys").obj(name)))

    @Test
    fun `a site says who it is`() {
        val said = checkNotNull(verifySelfSigned(osp.str("descriptor"), Kind.SITE))
        val site = checkNotNull(readDescriptor(said.payload))
        assertEquals(osp.str("site") to key("site"), site.id to site.jwk)
        assertEquals(listOf(osp.obj("keys").str("seal_recipient")), site.seal)
    }

    @Test
    fun `an answer to an enrolment names our own keys, and any other is refused`() {
        val enrolment = osp.obj("enrolment")
        val own = mapOf(
            "site" to osp.str("site"),
            "j" to enrolment.obj("request").str("j"),
            "request_kid" to key("request").kid,
            "record_kid" to key("record").kid
        )

        fun read(message: String) = verify(message, Kind.ENROLLED, key("site"))?.let { readEnrolled(it, own) }
        val good = checkNotNull(read(enrolment.str("answer")))
        assertEquals(osp.str("device") to osp.str("account"), good.device to good.account)
        every(enrolment.objects("bad_answers"), atLeast = 9) { assertNull(read(it.str("message"))) }
    }

    @Test
    fun `a page of the pull has all that this app relies on`() {
        val page = checkNotNull(readPage(parseStrictObject(osp.obj("page").str("body"))))
        assertEquals(osp.str("site") to osp.str("device"), page.site to page.device)
        assertTrue(page.items.isNotEmpty() && page.items.all { !it.put || fits(it.kind, it.data) })
    }

    @Test
    fun `receipts are read, and those of another site or a later version are not`() {
        fun read(v: JsonObject) =
            verify(v.str("message"), Kind.RECEIPT, key("site"))?.let { readReceipt(it, osp.str("site")) }
        every(osp.objects("receipts"), atLeast = 5) { assertNotNull(read(it)) }
        val none =
            setOf("no hash", "from another site", "later version", "signed by another key", "another kind of message")
        val bad = osp.objects("bad_receipts").filter { it.str("name") in none }
        every(bad, atLeast = none.size) { assertNull(read(it)) }
    }

    // ---- Field by field ----

    @Test
    fun `rules that are missing, wrong or unusable become the nearest that work`() {
        assertEquals(Policy(), readPolicy(null))
        assertEquals(Policy(), readPolicy(json("""{"pin_min":0,"lock_after_s":"5","max_file_bytes":-1}""")))
        val rules = json(
            """{"pin_min":2,"lock_after_s":1,"max_offline_days":30,"media_network":"wifi","max_file_bytes":5,
                "min_app":"1.2"}"""
        )
        val read = readPolicy(rules)
        assertEquals(listOf(4, 30, 30), read.run { listOf(pinMin, lockAfterSeconds, maxOfflineDays) })
        assertEquals(listOf(true, 5L, "1.2"), read.run { listOf(wifiOnly, maxFileBytes, minApp) })
        val most = readPolicy(json("""{"pin_min":100,"lock_after_s":9000000,"max_offline_days":9000000000000}"""))
        assertEquals(listOf(64, 86_400, 1_000_000), most.run { listOf(pinMin, lockAfterSeconds, maxOfflineDays) })
        assertEquals(Policy().maxFileBytes, readPolicy(json("""{"max_file_bytes":9007199254740991}""")).maxFileBytes)
    }

    @Test
    fun `a site without a usable key is no site`() {
        val seal = TestIdentity.make().recipient
        val key = TestKey.make().jwk.toJson()
        val whole = """{"v":1,"id":"s","name":"Site","url":"https://a.example","jwk":$key,"seal":["$seal"],"iat":5}"""
        val site = checkNotNull(readDescriptor(json(whole)))
        assertEquals(listOf("s", "Site", "https://a.example", 5L), site.run { listOf(id, name, url, iat) })
        assertNull(site.nextJwk)
        val broken = listOf(
            "\"v\":1" to "\"v\":2",
            "\"id\":\"s\"" to "\"id\":\"\"",
            "\"$seal\"" to "",
            "\"$seal\"" to "\"$seal\",\"age1other\"",
            "\"iat\":5" to "\"iat\":\"5\"",
            "P-256" to "P-384"
        )
        for ((from, to) in broken) assertNull(to, readDescriptor(json(whole.replace(from, to))))
    }

    /** The rest of the description counts all the same: without it nobody could follow the server to a real certificate. */
    @Test
    fun `a site names at most four authorities, and a list that cannot be read names nobody`() {
        val seal = TestIdentity.make().recipient
        val key = TestKey.make().jwk.toJson()

        fun named(tls: String) = checkNotNull(
            readDescriptor(
                json("""{"v":1,"id":"s","name":"S","url":"https://a.lan","jwk":$key,"seal":["$seal"],"iat":5$tls}""")
            )
        ).tls
        assertEquals(listOf("a", "b"), named(""","tls":["a","b"]"""))
        assertEquals(listOf("a", "b", "c", "d"), named(""","tls":["a","b","c","d","e"]"""))
        val broken = listOf("", ""","tls":[]""", ""","tls":null""", ""","tls":"a"""", ""","tls":["a",5]""")
        for (tls in broken) assertEquals(tls, emptyList<String>(), named(tls))
    }

    @Test
    fun `a page with an item that this app cannot read is no page`() {
        fun page(items: String) = readPage(
            json("""{"v":1,"site":"s","device":"d","reset":true,"more":false,"cursor":"c","time":1,"items":[$items]}""")
        )
        val good = checkNotNull(page("""{"kind":"new kind","id":"1","op":"put","data":{"x":1}}"""))
        assertEquals(listOf(true, false), listOf(good.reset, good.more))
        assertEquals("new kind", good.items.single().kind)
        val gone = checkNotNull(page("""{"kind":"form","id":"1","op":"delete"}""")).items.single()
        assertEquals(PageItem("form", "1", put = false, noData), gone)
        val bad = listOf(
            """{"kind":"form","id":"","op":"delete"}""",
            """{"kind":"form","id":"1","op":"put"}""",
            """{"kind":"form","id":"1","op":"change","data":{}}""",
            """{"kind":"form","id":"1","op":"put","data":{"name":"Form"}}""",
            """{"kind":"list","id":"1","op":"put","data":{"name":"People"}}""",
            """{"kind":"entity","id":"1","op":"put",
                "data":{"list":"l","uuid":"u","label":"L","version":"1","data":{}}}""",
            """{"kind":"command","id":"1","op":"put","data":{"type":"resend","since":-1}}""",
            """{"kind":"submission","id":"1","op":"put","data":{"instance":"i"}}""",
            """{"kind":"site","id":"1","op":"put","data":{"descriptor":"d"}}""",
            "5"
        )
        for (item in bad) assertNull(item, page(item))
    }

    @Test
    fun `a form is read with what it does not say`() {
        val form = json(
            """{"project":"p","xml_form_id":"f","name":"F","titles":{"bn":"\u09ab"},"version_id":"v","version":"1",
                "state":"open","xform":{"sha256":"$HASH","size":5},"encryption":{"mode":"sealed"},
                "attachments":[{"name":"a.png","type":"image/png","sha256":"$HASH","size":7},
                {"name":"b.csv","list":"l"}],
                "settings":{"keep_sent_days":3}}"""
        )
        assertTrue(fits("form", form))
        val read = ItemKind.FORM.read("id", form)
        assertEquals(Digest(HASH, 5), read.xform)
        assertEquals(mapOf("bn" to "\u09ab"), read.titles)
        assertEquals(
            listOf(
                FormAttachment("a.png", "image/png", Digest(HASH, 7), null),
                FormAttachment("b.csv", "", null, "l")
            ),
            read.attachments
        )
        // Finished records go by themselves unless the form says no, and nobody may change them unless it says yes.
        assertEquals(FormSettings(autoSend = true, keepSentDays = 3, allowEditSent = false), read.settings)
        assertEquals("", ItemKind.FORM.read("id", noData).name)
        assertEquals(CommandItem("wipe", 0, "drop"), readCommand(json("""{"type":"wipe","records":"drop"}""")))
        assertEquals(
            mapOf("a" to "x", "b" to "5", "c" to "true", "d" to "", "e" to "[1]"),
            textValues(json("""{"a":"x","b":5,"c":true,"d":null,"e":[1]}"""))
        )
    }

    @Test
    fun `results of sending are read one by one`() {
        val results = readResults(
            json(
                """{"results":[{"package":"p","state":"missing","missing":[{"sha256":"$HASH","have":5},{"sha256":"x"}]},
                    {"package":"q","state":"done","receipt":"r"},{"package":"s","state":"failed","code":"busy"},7]}"""
            )
        )
        assertEquals(
            listOf(
                PackageResult("p", "missing", "", "", listOf(Missing(HASH, 5))),
                PackageResult("q", "done", "r", "", emptyList()),
                PackageResult("s", "failed", "", "busy", emptyList()),
                PackageResult("", "", "", "", emptyList())
            ),
            results
        )
        assertNull(readResults(noData))
        val hello = """{"osp":[1],"site":"s","name":"N","fingerprints":["f"],"time":5,"nonce":"n"}"""
        assertEquals(Hello(listOf(1), "s", "N", listOf("f"), 5, "n"), readHello(json(hello)))
        assertNull(readHello(json(hello.replace("\"nonce\"", "\"other\""))))
    }
}
