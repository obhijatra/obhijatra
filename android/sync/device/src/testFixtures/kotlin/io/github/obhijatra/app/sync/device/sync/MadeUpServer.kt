// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.core.crypto.base64url
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.randomBytes
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.sha256Base64url
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.core.crypto.verify
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.siteIdentity
import io.github.obhijatra.app.sync.device.vault.with
import java.io.IOException
import kotlin.math.abs
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put

/**
 * A small server that follows contracts/osp-v1.md to the letter, in plain memory. It handles one request at a
 * time and completely: what it changes is changed when [handle] returns. A phone that sends what no phone may send
 * gets an AssertionError.
 */
class MadeUpServer(
    private val clock: () -> Long,
    var url: String = "https://survey.example.org",
    /** Of the site. It is no secret, so somebody else's server can give the same one. */
    val id: String = uuid()
) {
    var key = TestKey.make()

    /** The key that will take the place of the one it signs with now. */
    var nextKey: TestKey? = null

    /** The administrator has set an address. */
    var announces = true

    /** Opens the records, and the keys to seal them with. */
    var identity: TestIdentity = siteIdentity
    var seal = listOf(identity.recipient)

    /** The authorities that it has made itself, by any name: only :core:network reads what is in a certificate. */
    var tls = emptyList<String>()

    /** So many news at most go into one page, whatever a phone asks for. */
    var largestPage = Int.MAX_VALUE

    /** How far the server's clock is ahead of the phone's. */
    var ahead = 0L
    val now: Long get() = clock() + ahead

    val devices = mutableMapOf<String, ServerDevice>()
    val packages = MadeUpPackages(this)
    val files = mutableMapOf<String, ByteArray>()

    /** Every request as "METHOD /path", without what follows a "?". */
    val log = mutableListOf<String>()

    private class NewCode(val account: String, val name: String, var device: String? = null)

    private class Change(
        val seq: Long,
        val kind: String,
        val id: String,
        val data: JsonObject?,
        /** Whose it is; everybody gets what belongs to nobody. */
        val account: String?
    )

    private class Command(val data: JsonObject, val device: String?)

    private val codes = mutableMapOf<String, NewCode>()
    private val commands = linkedMapOf<String, Command>()

    /** Devices that have reported that they are wiped. */
    private val wiped = mutableSetOf<String>()

    /** Every form and version that this server has published. */
    private val published = mutableSetOf<String>()
    private val nonces = mutableMapOf<String, Long>()
    private val used = mutableSetOf<String>()
    private val changes = linkedMapOf<String, Change>()
    private var seq = 0L
    private var epoch = 1L

    init {
        describe()
    }

    // ---- What an administrator does ----

    /** Sends every phone the site item, with a new descriptor and perhaps another policy. */
    fun describe(policy: String = "{}") {
        val usual = """{"pin_min":6,"lock_after_s":900,"max_offline_days":30,"media_network":"any",
            "max_file_bytes":${499 shl 20},"min_app":"0.1.0"}"""
        put(
            "site",
            id,
            buildJsonObject {
                put("name", NAME)
                put("languages", JsonArray(listOf("en", "bn").map(::JsonPrimitive)))
                put("policy", json(usual).with(policy))
                put("descriptor", descriptor())
            }
        )
    }

    fun descriptor(change: JsonObject.() -> JsonObject = { this }): String {
        val site = buildJsonObject {
            put("v", 1)
            put("id", id)
            put("name", NAME)
            if (announces) put("url", url)
            put("jwk", key.jwk.toJson())
            nextKey?.let { put("next_jwk", it.jwk.toJson()) }
            put("seal", JsonArray(seal.map(::JsonPrimitive)))
            put("iat", now)
            if (tls.isNotEmpty()) put("tls", JsonArray(tls.map(::JsonPrimitive)))
        }
        return sign(Kind.SITE, site.change(), key)
    }

    fun newCode(account: String = uuid(), name: String = "Test Collector"): String {
        val code = randomBytes(10).map { ALPHABET[it.toInt() and 31] }.joinToString("")
        codes[code] = NewCode(account, name)
        return code
    }

    fun link(code: String) = "$url/collect/#e=$code.${key.jwk.kid}"

    fun put(kind: String, id: String, data: JsonObject, account: String? = null) {
        if (kind == "form") published += "$id|${data["version_id"].asText()}"
        changes["$kind|$id"] = Change(++seq, kind, id, data, account)
    }

    fun delete(kind: String, id: String) {
        changes["$kind|$id"] = Change(++seq, kind, id, null, changes["$kind|$id"]?.account)
    }

    fun item(kind: String, id: String): JsonObject? = changes["$kind|$id"]?.data

    fun isPublished(form: String?, version: String?) = "$form|$version" in published

    /** Gives an order to one phone or to all. It is on each page until a phone has reported on it. */
    fun order(id: String, data: String, device: String? = null) {
        commands[id] = Command(json(data), device)
    }

    /** Tells the person what became of a record. */
    fun review(instance: String, state: String, change: String = "{}") {
        val item = packages.itemOf(instance)
        val now = changes["submission|$item"]
        val data = (now?.data ?: JsonObject(emptyMap()))
            .with("""{"instance":"$instance","state":"$state","note":"","may_edit":false}""").with(change)
        put("submission", item, data, now?.account)
    }

    /** The server was set up again from a backup in which it knew no phone, no record and perhaps no form. */
    fun restore(forms: Boolean) {
        devices.clear()
        packages.forget()
        if (!forms) published.clear()
        startAgain { kind, _ -> kind == "submission" || (!forms && kind == "form") }
    }

    fun revoke(status: String = "device_revoked", refused: Boolean = false) {
        for (d in devices.values) {
            d.status = status
            d.refused = refused
        }
    }

    /** The rights of all phones changed so much that they begin again. */
    fun startAgain(without: (kind: String, id: String) -> Boolean = { _, _ -> false }) {
        epoch++
        changes.values.removeAll { without(it.kind, it.id) }
    }

    /** Offers a file to phones and returns what an item says about it. */
    fun addFile(bytes: ByteArray): JsonObject {
        val sha256 = sha256(bytes)
        files[sha256] = bytes
        return json("""{"sha256":"$sha256","size":${bytes.size}}""")
    }

    /** Publishes a form and returns its item. */
    fun addForm(id: String, change: String = "{}", xform: String = "<h:html>made up</h:html>"): JsonObject {
        val form = json(
            """{"project":"project-1","xml_form_id":"household","name":"Household visit","titles":{},
                "version_id":"$id-v1","version":"2026122601","state":"open","xform":${addFile(xform.utf8())},
                "attachments":[],"encryption":{"mode":"sealed"},
                "settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":true}}"""
        ).with(change)
        put("form", id, form)
        return form
    }

    // ---- Requests ----

    fun handle(request: HttpRequest): Reply {
        if (!request.url.startsWith("$url/")) throw IOException("no such host")
        val path = request.url.removePrefix(url)
        log += "${request.method} ${path.substringBefore('?')}"
        if (request.method == "GET" && path == "/osp/v1/hello") return hello()
        if (request.method == "GET" && path == "/osp/v1/site") {
            return reply(buildJsonObject { put("site", descriptor()) })
        }
        val body = request.body ?: ByteArray(0)
        val enrolling = request.method == "POST" && path == "/osp/v1/enrol"
        val enrolment = if (enrolling) openEnrolment(body) ?: return refuse(400, "cannot_open") else null
        val token = request.headers["Obhijatra-Request"].orEmpty()
        val device = if (enrolling) null else devices[claimedKid(token)] ?: return refuse(401, "unknown_device")
        val signer = enrolment?.let { Jwk.of(it.getValue("request_jwk").jsonObject) } ?: device?.request
        val claims = verify(token, Kind.REQUEST, checkNotNull(signer))
        val hash = if (body.isEmpty()) null else sha256Base64url(body)
        val isRight = claims != null && claims["s"].asText() == id && claims["m"].asText() == request.method &&
            claims["u"].asText() == path && claims["b"].asText() == hash
        if (!isRight || !J.matches(claims["j"].asText().orEmpty())) return refuse(401, "bad_signature")
        val j = claims["j"].asText().orEmpty()
        val life = nonces[claims["n"].asText()] ?: 0
        if (life < now || !used.add(j)) return refuse(401, "nonce_expired")
        if (device != null && device.status != "active" && !mayStill(device, path)) return refuse(401, device.status)
        val reply = if (device == null) enrol(checkNotNull(enrolment), j) else route(request, path, body, j, device)
        val skew = checkNotNull(claims["t"].asWhole()) - now
        val more = buildMap {
            put("Obhijatra-Nonce", nonce())
            if (abs(skew) > TWO_DAYS) put("Obhijatra-Clock-Skew", "$skew")
        }
        return Reply(reply.status, reply.body, more + reply.headers)
    }

    /** What a phone may still do after it was revoked, or after its person's account was disabled. */
    private fun mayStill(d: ServerDevice, path: String): Boolean {
        val wiping = ordersFor(d).any { (_, data) -> data["type"].asText() == "wipe" }
        return when {
            path.startsWith("/osp/v1/pull?") -> wiping
            path == "/osp/v1/checkin" -> wiping || d.id in wiped || !d.refused
            else -> path.startsWith("/osp/v1/packages") && !d.refused
        }
    }

    private fun ordersFor(d: ServerDevice): List<Pair<String, JsonObject>> =
        commands.filter { (_, c) -> c.device == null || c.device == d.id }.map { (id, c) -> id to c.data }

    /** Forgets all nonces, as a restart does. */
    fun forgetNonces() = nonces.clear()

    private fun route(r: HttpRequest, path: String, body: ByteArray, j: String, d: ServerDevice): Reply {
        val file = Regex("/osp/v1/blobs/([0-9a-f]{64})").matchEntire(path)
        val part = Regex("/osp/v1/packages/([^/]+)/blobs/([0-9a-f]{64})").matchEntire(path)
        return when {
            r.method == "GET" && path.startsWith("/osp/v1/pull?") -> pull(path, j, d)

            r.method == "GET" && file != null -> file(file.groupValues[1], r.headers["Range"])

            r.method == "POST" && path == "/osp/v1/packages" -> packages.push(body, d)

            r.method == "PATCH" && part != null -> {
                val (_, id, sha256) = part.groupValues
                packages.append(d, id, sha256, r.headers.getValue("Upload-Offset").toLong(), body)
            }

            path == "/osp/v1/checkin" -> checkIn(body, d)

            else -> refuse(404, "not_found")
        }
    }

    private fun nonce(): String = base64url(randomBytes(12)).also { nonces[it] = now + NONCE_LIFE }

    fun refuse(status: Int, code: String): Reply {
        val body = json("""{"status":$status,"code":"$code"}""")
        return reply(body, mapOf("Obhijatra-Nonce" to nonce()), status)
    }

    private fun hello() = reply(
        buildJsonObject {
            put("osp", JsonArray(listOf(JsonPrimitive(1))))
            put("site", id)
            put("name", NAME)
            put("fingerprints", JsonArray(listOfNotNull(key, nextKey).map { JsonPrimitive(it.jwk.kid) }))
            put("time", now)
            put("nonce", nonce())
        }
    )

    private fun openEnrolment(body: ByteArray): JsonObject? = try {
        val sealed = parseStrictObject(body)["sealed"].asText()?.let(::fromBase64url)
        sealed?.let { parseStrictObject(identity.open(it)) }
    } catch (_: Exception) {
        null
    }

    private fun enrol(b: JsonObject, j: String): Reply {
        val message = b["enrolment"].asText().orEmpty()
        val claimed = parseStrictObject(checkNotNull(fromBase64url(message.split('.')[1])))
        val record = checkNotNull(Jwk.of(claimed.getValue("record_jwk").jsonObject))
        val request = checkNotNull(Jwk.of(b.getValue("request_jwk").jsonObject))
        val enrolment = verify(message, Kind.ENROL, record)
        val isRight = enrolment != null && enrolment["code"] == b["code"] && enrolment["site"].asText() == id &&
            enrolment["request_kid"].asText() == request.kid
        if (!isRight) return refuse(401, "bad_signature")
        // The same phone may ask again when the answer was lost; nobody else can use the code.
        val code = codes[b["code"].asText()]?.takeIf { it.device == null || it.device == request.kid }
            ?: return refuse(410, "code_invalid")
        val known = devices[request.kid]
        if (known != null && code.device == null) return refuse(409, "key_in_use")
        code.device = request.kid
        val device = known ?: ServerDevice(uuid(), code.account, request, record)
        devices[request.kid] = device
        val enrolled = buildJsonObject {
            put("v", 1)
            put("site", id)
            put("j", j)
            put("device", device.id)
            put(
                "account",
                buildJsonObject {
                    put("id", code.account)
                    put("name", code.name)
                }
            )
            put("request_kid", request.kid)
            put("record_kid", device.record.kid)
            put("iat", now)
        }
        return reply(buildJsonObject { put("enrolled", sign(Kind.ENROLLED, enrolled, key)) })
    }

    private fun pull(path: String, j: String, d: ServerDevice): Reply {
        val query = path.substringAfter('?').split('&').associate { it.substringBefore('=') to it.substringAfter('=') }
        val sent = query["cursor"].orEmpty()
        val cursor = fromBase64url(sent)?.takeIf { sent.isNotEmpty() }?.let { parseStrictObject(text(it)) }
        val reset = cursor?.get("epoch").asWhole() != epoch
        val whole = reset || cursor?.get("whole").asWhole() == 1L
        val after = if (reset) 0 else checkNotNull(cursor?.get("seq").asWhole())
        // Deletions mean nothing to a phone that begins again.
        val waiting = changes.values
            .filter { it.seq > after && !(whole && it.data == null) && (it.account == null || it.account == d.account) }
            .sortedBy { it.seq }
        // A phone that was cut off hears only the order to wipe.
        val cut = d.status != "active"
        val items = if (cut) emptyList() else waiting.take(minOf(query.getValue("limit").toInt(), largestPage))
        val more = !cut && waiting.size > items.size
        val orders = ordersFor(d).filter { (_, data) -> !cut || data["type"].asText() == "wipe" }
            .map { (id, data) -> item("command", id, data) }
        val last = items.lastOrNull()?.seq ?: after
        val next = """{"epoch":$epoch,"seq":$last,"whole":${if (whole && more) 1 else 0}}"""
        val body = buildJsonObject {
            put("v", 1)
            put("site", id)
            put("device", d.id)
            put("reset", reset && !cut)
            put("more", more)
            put("cursor", if (cut) sent else base64url(next.utf8()))
            put("time", now)
            put("items", JsonArray(orders + items.map { item(it.kind, it.id, it.data) }))
        }
        val page = json("""{"sha256":"${sha256(body.toString())}","j":"$j","device":"${d.id}","iat":$now}""")
        return reply(body, mapOf("Obhijatra-Page" to sign(Kind.PAGE, page, key)))
    }

    private fun item(kind: String, id: String, data: JsonObject?) = buildJsonObject {
        put("kind", kind)
        put("id", id)
        put("op", if (data == null) "delete" else "put")
        data?.let { put("data", it) }
    }

    private fun file(sha256: String, range: String?): Reply {
        val file = files[sha256] ?: return refuse(404, "not_found")
        val part = Regex("bytes=(\\d+)-(\\d+)").matchEntire(range.orEmpty()) ?: return Reply(200, file)
        val (from, to) = part.destructured
        return Reply(206, file.copyOfRange(from.toInt(), minOf(file.size, to.toInt() + 1)))
    }

    private fun checkIn(body: ByteArray, d: ServerDevice): Reply {
        val news = parseStrictObject(body)
        d.checkIns += news
        for (done in news.getValue("commands").jsonArray) {
            val command = done.jsonObject["id"].asText()
            if (commands[command]?.data?.get("type").asText() == "wipe") {
                d.status = "device_revoked"
                wiped += d.id
            }
            commands -= command.orEmpty()
        }
        return Reply(204)
    }

    private companion object {
        const val NAME = "Test Organisation"
        const val ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
        const val NONCE_LIFE = 10 * 60_000L
        const val TWO_DAYS = 2 * 24 * 3_600_000L
        val J = Regex("[A-Za-z0-9_-]{22,64}")
    }
}
