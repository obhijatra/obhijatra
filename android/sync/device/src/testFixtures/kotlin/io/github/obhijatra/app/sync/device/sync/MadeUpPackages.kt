// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.signedHash
import io.github.obhijatra.app.core.crypto.verify
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.with
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put

/** A record that a server has stored. */
class Received(
    val form: String,
    val instance: String,
    val replaces: String?,
    val xml: String,
    val files: List<ReceivedFile>,
    val device: String,
    val client: JsonObject
)

class ReceivedFile(
    val name: String,
    val type: String,
    val sha256: String,
    /** Empty for one that came with an earlier revision, until the server has found it there. */
    var bytes: ByteArray,
    /** The earlier revision it came with. */
    val from: String?
)

/** The part of a [MadeUpServer] that takes in records. */
class MadeUpPackages(private val server: MadeUpServer) {
    private class Part(val size: Int, var bytes: ByteArray = ByteArray(0))

    private class ServerPackage(
        val manifest: String,
        val payload: JsonObject,
        val device: String,
        val parts: Map<String, Part>
    ) {
        var receipt: String? = null
    }

    private val packages = linkedMapOf<String, ServerPackage>()

    /** What has arrived in full, by instance. */
    val records = linkedMapOf<String, Received>()

    /** The instance of every record that was stored, in order. One that is there twice is a fault. */
    val stored = mutableListOf<String>()

    /** Refuses records with a final, signed answer, or puts them aside. Each gives a reason, or null. */
    var reject: (manifest: JsonObject) -> String? = { null }
    var quarantine: (manifest: JsonObject) -> String? = { null }

    /** Packages it cannot deal with now, although nothing is wrong with them. */
    var fail: (manifest: JsonObject) -> String? = { null }

    /** "waiting" or "done": whether the changes of lists in a record have been dealt with. */
    var lists: (Received) -> String = { "done" }

    fun manifests(): List<JsonObject> = packages.values.map { it.payload }

    fun forget() {
        packages.clear()
        records.clear()
    }

    /** Knows nothing of one package any more. */
    fun forget(id: String) {
        packages -= id
    }

    /** Throws away the pieces of files that have not arrived in full, as after 30 days. */
    fun forgetPieces() {
        packages.values.flatMap { it.parts.values }.filter { it.bytes.size < it.size }
            .forEach { it.bytes = ByteArray(0) }
    }

    /** The ID of the item that tells a person about a record, the same for all its revisions. */
    fun itemOf(instance: String): String = "record-" + generateSequence(instance) { records[it]?.replaces }.last()

    fun push(body: ByteArray, d: ServerDevice): Reply {
        val packages = parseStrictObject(body).getValue("packages").jsonArray.map { it.jsonObject }
        if (packages.size > 50 || body.size > 2 shl 20) return server.refuse(413, "too_large")
        return reply(buildJsonObject { put("results", JsonArray(packages.map { take(it, d) })) })
    }

    private fun take(sent: JsonObject, d: ServerDevice): JsonObject {
        val manifest = sent["manifest"].asText().orEmpty()
        val payload = verify(manifest, Kind.PACKAGE, d.record) ?: fault("a manifest with a bad signature")
        val names = listOf("device" to d.id, "account" to d.account, "site" to server.id)
        if (names.any { (name, value) -> payload[name].asText() != value }) fault("a manifest under a wrong name")
        val id = payload["package"].asText().orEmpty()
        server.packages.fail(payload)?.let { return json("""{"package":"$id","state":"failed","code":"$it"}""") }
        val p = packages.getOrPut(id) { announce(manifest, payload, d) }
        if (p.manifest != manifest) fault("two manifests for one package")
        val sha256 = payload.getValue("content").jsonObject["sha256"].asText().orEmpty()
        val first = p.parts.getValue(sha256)
        val content = sent["content"].asText()?.let(::fromBase64url)
        if (content != null && first.bytes.size < first.size && sha256(content) == sha256) first.bytes = content
        return stateOf(id, p, d)
    }

    private fun announce(manifest: String, payload: JsonObject, d: ServerDevice): ServerPackage {
        val parts = listOf(payload.getValue("content")) + payload.getValue("files").jsonArray
        val seq = checkNotNull(payload["seq"].asWhole())
        if (seq == d.seq + 1 && payload["prev"].asText().orEmpty() != d.last) fault("a broken chain of packages")
        d.seq = seq
        d.last = signedHash(manifest)
        return ServerPackage(
            manifest,
            payload,
            d.id,
            parts.map { it.jsonObject }.associate {
                it["sha256"].asText().orEmpty() to Part(checkNotNull(it["size"].asWhole()).toInt())
            }
        )
    }

    private fun stateOf(id: String, p: ServerPackage, d: ServerDevice): JsonObject {
        val missing = p.parts.filterValues { it.bytes.size < it.size }.map { (sha256, part) ->
            json("""{"sha256":"$sha256","size":${part.size},"have":${part.bytes.size}}""")
        }
        return buildJsonObject {
            put("package", id)
            put("state", if (missing.isEmpty()) "complete" else "incomplete")
            if (missing.isEmpty()) put("receipt", receiptOf(p, d)) else put("missing", JsonArray(missing))
        }
    }

    /** The very same receipt every time, unless the server signs with another key now. */
    private fun receiptOf(p: ServerPackage, d: ServerDevice): String {
        val receipt = p.receipt ?: receive(p, d)
        val same = claimedKid(receipt) == server.key.jwk.kid
        return (if (same) receipt else sign(Kind.RECEIPT, payloadOf(receipt), server.key)).also { p.receipt = it }
    }

    private fun payloadOf(message: String) = parseStrictObject(checkNotNull(fromBase64url(message.split('.')[1])))

    fun append(d: ServerDevice, id: String, sha256: String, offset: Long, body: ByteArray): Reply {
        val p = packages[id]
        val part = p?.parts?.get(sha256)
        if (part == null || p.device != d.id) return server.refuse(404, "not_found")
        if (offset != part.bytes.size.toLong()) {
            return reply(json("""{"code":"wrong_offset","have":${part.bytes.size}}"""), status = 409)
        }
        if (body.size > 4 shl 20) return server.refuse(413, "too_large")
        part.bytes += body
        if (part.bytes.size == part.size && sha256(part.bytes) != sha256) part.bytes = ByteArray(0)
        val state = stateOf(id, p, d)
        return reply(JsonObject(state + ("have" to JsonPrimitive(part.bytes.size))))
    }

    /** What the holder of an identity reads in a package that has arrived. */
    fun openFor(id: String, identity: TestIdentity): Received = packages.getValue(id).let { p ->
        openPackage(p.payload, identity) { p.parts.getValue(it).bytes }
    }

    /** Opens, checks and stores a complete package, and signs the receipt. */
    private fun receive(p: ServerPackage, d: ServerDevice): String {
        val m = p.payload

        fun receipt(status: String, reason: String = "") = sign(
            Kind.RECEIPT,
            buildJsonObject {
                put("v", 1)
                put("site", server.id)
                put("device", d.id)
                put("package", m.getValue("package"))
                put("manifest", signedHash(p.manifest))
                put("status", status)
                put("reason", reason)
                put("instance", m.getValue("instance"))
                put("at", server.now)
            },
            server.key
        )
        val isKnown = server.isPublished(m["form"].asText(), m["version"].asText())
        (reject(m) ?: if (isKnown) null else "unknown_form")?.let { return receipt("rejected", it) }
        var held = if (d.status == "active") quarantine(m) else d.status
        val id = m["package"].asText().orEmpty()
        val record = if (m["mode"].asText() == "e2ee") unread(m) else openFor(id, server.identity)
        if (isCalledOtherwise(record)) held = held ?: "manifest_mismatch"
        records[record.instance]?.let { known ->
            val same = known.xml == record.xml && known.files.size == record.files.size &&
                known.files.zip(record.files).all { (a, b) -> a.bytes.contentEquals(b.bytes) }
            return if (same) receipt("duplicate") else receipt("rejected", "hash_conflict")
        }
        val earlier = generateSequence(records[record.replaces]) { records[it.replaces] }.associateBy { it.instance }
        for (file in record.files.filter { it.from != null }) {
            val same = earlier[file.from]?.files?.find { it.name == file.name && it.sha256 == file.sha256 }
            if (same != null) file.bytes = same.bytes else held = "file_missing"
        }
        records[record.instance] = record
        stored += record.instance
        tell(record, d.account, held != null)
        return if (held != null) receipt("quarantined", held) else receipt("accepted")
    }

    /** Tells the person's phones about a record that has arrived. */
    private fun tell(r: Received, account: String, held: Boolean) {
        val item = itemOf(r.instance)
        val now = server.item("submission", item)
        val settings = server.item("form", r.form)?.get("settings") as? JsonObject
        val mayEdit = settings?.get("allow_edit_sent") == JsonPrimitive(true)
        val fresh = """{"instance":"${r.instance}","form":"${r.form}","state":"received","note":""}"""
        // A revision that was put aside does not count, so the item goes on naming the one before it.
        val counts = if (held && now != null) now else json(fresh)
        val revision = (now?.get("revision").asWhole() ?: 0) + 1
        val data = JsonObject(mapOf("may_edit" to JsonPrimitive(mayEdit)) + counts)
            .with("""{"revision":$revision,"lists":"${lists(r)}"}""")
        server.put("submission", item, data, account)
    }

    /** Most records in these tests say nothing about themselves. One that does must say what its manifest says. */
    private fun isCalledOtherwise(r: Received): Boolean {
        fun said(name: String) = Regex("<(?:orx:)?$name>([^<]*)<").find(r.xml)?.groupValues?.get(1)
        val own = said("instanceID") ?: return false
        return own != r.instance || said("deprecatedID").orEmpty() != r.replaces.orEmpty()
    }

    /** All that a server knows of a record that only the holders of the keys can open. */
    private fun unread(m: JsonObject) = Received(
        form = m["form"].asText().orEmpty(),
        instance = m["instance"].asText().orEmpty(),
        replaces = m["replaces"].asText(),
        xml = "",
        files = emptyList(),
        device = m["device"].asText().orEmpty(),
        client = JsonObject(emptyMap())
    )
}

private fun fault(what: String): Nothing = throw AssertionError("the app sent $what")

/** Opens the sealed content with somebody's key and checks it against contracts/crypto-v1.md, section 3. */
fun openPackage(m: JsonObject, identity: TestIdentity, sealed: (sha256: String) -> ByteArray): Received {
    fun read(sha256: String): ByteArray {
        val bytes = sealed(sha256)
        if (sha256(bytes) != sha256) fault("a sealed file with the wrong hash")
        return identity.open(bytes)
    }

    val content = parseStrictObject(read(m.getValue("content").jsonObject["sha256"].asText().orEmpty()))
    if (content["format"].asText() != "obhijatra-content/1") fault("content of a wrong format")
    val named = m.getValue("files").jsonArray.map { it.jsonObject["sha256"].asText() }
    val files = content.getValue("files").jsonArray.map { it.jsonObject }
    if (files.mapNotNull { it["blob"].asText() }.toSet() != named.toSet()) fault("files that it did not name")
    return Received(
        form = m["form"].asText().orEmpty(),
        instance = m["instance"].asText().orEmpty(),
        replaces = m["replaces"].asText(),
        xml = content["instance"].asText().orEmpty(),
        files = files.map { f ->
            val name = f["name"].asText().orEmpty()
            val sha256 = f["sha256"].asText().orEmpty()
            val bytes = f["blob"].asText()?.let(::read)
            if (bytes != null && (bytes.size.toLong() != f["size"].asWhole() || sha256(bytes) != sha256)) {
                fault("the file $name, which is not what it says")
            }
            ReceivedFile(name, f["type"].asText().orEmpty(), sha256, bytes ?: ByteArray(0), f["from"].asText())
        },
        device = m["device"].asText().orEmpty(),
        client = (content["client"] ?: JsonNull) as? JsonObject ?: JsonObject(emptyMap())
    )
}
