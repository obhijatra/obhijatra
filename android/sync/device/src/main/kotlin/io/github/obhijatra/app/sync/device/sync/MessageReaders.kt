// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Digest
import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.core.crypto.isRecipient
import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull

// Each reader returns null for a message that is not what the contract says.

internal val noData = JsonObject(emptyMap())

fun readHello(v: JsonObject): Hello? {
    val osp = v["osp"] as? JsonArray ?: return null
    return Hello(
        osp = osp.mapNotNull { it.asWhole() },
        site = v["site"].asText() ?: return null,
        name = v["name"].asText() ?: return null,
        fingerprints = v["fingerprints"].asTexts() ?: return null,
        time = v["time"].asSize() ?: return null,
        nonce = v["nonce"].asText() ?: return null
    )
}

fun readDescriptor(v: JsonObject): SiteDescriptor? {
    if (v["v"].asWhole() != 1L) return null
    return SiteDescriptor(
        id = v["id"].asText()?.ifEmpty { null } ?: return null,
        name = v["name"].asText() ?: return null,
        url = v["url"].asText().orEmpty(),
        jwk = Jwk.of(v["jwk"]) ?: return null,
        nextJwk = Jwk.of(v["next_jwk"]),
        seal = v["seal"].asTexts()?.takeIf { it.isNotEmpty() && it.all(::isRecipient) } ?: return null,
        iat = v["iat"].asSize() ?: return null,
        // A list that cannot be read names nobody. Whoever checks a certificate reads what is in it.
        tls = v["tls"].asTexts().orEmpty().take(OfficeAuthorities.MOST)
    )
}

/**
 * Reads the administrator's rules. A number that is missing or 0 sets no limit, and one that would make the
 * app unusable or unsafe is taken as the nearest that does not.
 */
fun readPolicy(v: JsonElement?): Policy {
    val rules = v as? JsonObject ?: return Policy()

    fun within(name: String, otherwise: Long, range: LongRange) =
        rules[name].asSize()?.takeIf { it > 0 }?.coerceIn(range) ?: otherwise

    val default = Policy()
    return Policy(
        pinMin = within("pin_min", default.pinMin.toLong(), 4L..64L).toInt(),
        lockAfterSeconds = within("lock_after_s", default.lockAfterSeconds.toLong(), 30L..86_400L).toInt(),
        maxOfflineDays = rules["max_offline_days"].asSize()?.toDays() ?: 0,
        wifiOnly = rules["media_network"].asText() == "wifi",
        maxFileBytes = within("max_file_bytes", default.maxFileBytes, 1L..default.maxFileBytes),
        minApp = rules["min_app"].asText().orEmpty()
    )
}

fun readPage(v: JsonObject): Page? {
    if (v["v"].asWhole() != 1L) return null
    val items = v["items"] as? JsonArray ?: return null
    return Page(
        site = v["site"].asText() ?: return null,
        device = v["device"].asText() ?: return null,
        reset = v["reset"].isTrue(),
        more = v["more"].isTrue(),
        cursor = v["cursor"].asText() ?: return null,
        time = v["time"].asSize() ?: return null,
        items = items.map { readItem(it) ?: return null }
    )
}

private fun readItem(v: JsonElement): PageItem? {
    if (v !is JsonObject) return null
    val kind = v["kind"].asText() ?: return null
    val id = v["id"].asText()?.ifEmpty { null } ?: return null
    if (v["op"].asText() == "delete") return PageItem(kind, id, put = false, noData)
    val data = v["data"] as? JsonObject ?: return null
    return if (v["op"].asText() == "put" && fits(kind, data)) PageItem(kind, id, put = true, data) else null
}

fun readResults(v: JsonObject): List<PackageResult>? = (v["results"] as? JsonArray)?.map { result ->
    val r = result as? JsonObject ?: noData
    PackageResult(
        packageId = r["package"].asText().orEmpty(),
        state = r["state"].asText().orEmpty(),
        receipt = r["receipt"].asText().orEmpty(),
        code = r["code"].asText().orEmpty(),
        missing = (r["missing"] as? JsonArray).orEmpty().mapNotNull(::readMissing)
    )
}

private fun readMissing(v: JsonElement): Missing? {
    val m = v as? JsonObject ?: return null
    return Missing(m["sha256"].asHash() ?: return null, m["have"].asSize() ?: return null)
}

private val statuses = setOf("accepted", "duplicate", "quarantined", "rejected")

fun readReceipt(v: JsonObject, site: String): Receipt? {
    if (v["v"].asWhole() != 1L || v["site"].asText() != site) return null
    return Receipt(
        device = v["device"].asText() ?: return null,
        packageId = v["package"].asText() ?: return null,
        manifest = v["manifest"].asHash() ?: return null,
        status = v["status"].asText()?.takeIf { it in statuses } ?: return null,
        reason = v["reason"].asText().orEmpty(),
        at = v["at"].asSize() ?: return null
    )
}

/**
 * Reads the answer to an enrolment; [own] says what it must repeat: "site", "j", "request_kid" and
 * "record_kid". Null if it is not for this phone.
 */
fun readEnrolled(v: JsonObject, own: Map<String, String>): Enrolled? {
    if (v["v"].asWhole() != 1L || own.any { (name, value) -> v[name].asText() != value }) return null
    val account = v["account"] as? JsonObject ?: return null
    return Enrolled(
        device = v["device"].asText()?.ifEmpty { null } ?: return null,
        account = account["id"].asText()?.ifEmpty { null } ?: return null,
        name = account["name"].asText() ?: return null
    )
}

internal fun JsonElement?.asSize(): Long? = asWhole()?.takeIf { it >= 0 }

private val hash = Regex("[0-9a-f]{64}")

internal fun JsonElement?.asHash(): String? = asText()?.takeIf(hash::matches)

/** Null unless every one of them is text. */
internal fun JsonElement?.asTexts(): List<String>? = (this as? JsonArray)?.map { it.asText() ?: return null }

internal fun JsonElement?.isTrue(): Boolean = (this as? JsonPrimitive)?.takeIf { !it.isString }?.booleanOrNull == true

/** A number of days that can be counted in milliseconds without running over. */
internal fun Long.toDays(): Int = coerceAtMost(1_000_000).toInt()

internal fun readDigest(v: JsonElement?): Digest? {
    val d = v as? JsonObject ?: return null
    return Digest(d["sha256"].asHash() ?: return null, d["size"].asSize() ?: return null)
}
