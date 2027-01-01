// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.base64url
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.seal
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.core.crypto.verify
import io.github.obhijatra.app.core.crypto.verifySelfSigned
import io.github.obhijatra.app.sync.device.AboutDevice
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.NewKey
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.vault.EnrolmentRow
import io.github.obhijatra.app.sync.device.vault.Granted
import io.github.obhijatra.app.sync.device.vault.OfficeRow
import io.github.obhijatra.app.sync.device.vault.Registry
import io.github.obhijatra.app.sync.device.vault.Tables
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** A code is worthless after this time, whatever the administrator chose. */
private const val FORGET_AFTER_MS = 7 * 24 * 3_600_000L
private const val MOST_ANSWER = 1 shl 20

/** How this app names itself to the server. */
internal const val PLATFORM = "android"

internal class DescribedSite(
    val descriptor: SiteDescriptor,
    val key: Jwk,
    /** The keys that have counted there, if the person has said yes to this one in their place. */
    val instead: List<Jwk> = emptyList()
) {
    val office get() = OfficeRow(listOf(key), descriptor.iat, descriptor.tls)

    /** True if its key is none of those which this phone knows at the site. If it knows none, nothing is new. */
    fun isNewTo(known: List<Jwk>) = known.isNotEmpty() && key !in known
}

/**
 * Asks a server who it is (contracts/osp-v1.md, section 3, step 1). A fingerprint, from a link or compared by the
 * person, proves the answer; without one it is only a claim.
 *
 * A server inside an office may have made its certificate itself. Then the first answer comes over a connection that
 * nobody has checked, and is used for one thing only: to ask again over one that is checked against the authorities it
 * names. Whoever stands in between can pass on what the real server says, but cannot show a certificate that fits it,
 * so he is found out here: before the person compares anything, and before the code leaves the phone.
 */
internal suspend fun describeSite(phone: Phone, url: String, fingerprint: String): DescribedSite = try {
    describeSite(phone, url, fingerprint, OfficeAuthorities.NONE)
} catch (e: DeviceError) {
    if (!e.isCode(Code.CERTIFICATE_UNKNOWN)) throw e
    val claimed = askUnchecked(phone, url)?.let(::readSelfSigned) ?: throw e
    if (fingerprint.isNotEmpty() && claimed.key.kid != fingerprint) throw DeviceError(Code.WRONG_SITE, cause = e)
    if (claimed.descriptor.tls.isEmpty()) throw e
    describeSite(phone, url, claimed.key.kid, claimed.office.forRequests())
}

private suspend fun describeSite(
    phone: Phone,
    url: String,
    fingerprint: String,
    office: OfficeAuthorities
): DescribedSite {
    val message = try {
        askOpenly(phone, "$url/osp/v1/site", office) { it.json(MOST_ANSWER)["site"].asText() }
    } catch (e: DeviceError) {
        // A page of another website, or a server that does not know this protocol.
        val status = e.facts.status
        throw if (status == 200 || status == 404) DeviceError(Code.NOT_SUPPORTED, ErrorFacts(status = status), e) else e
    }
    val site = message?.let(::readSelfSigned) ?: throw DeviceError(Code.NOT_SUPPORTED)
    if (fingerprint.isNotEmpty() && site.key.kid != fingerprint) throw DeviceError(Code.WRONG_SITE)
    return site
}

private fun readSelfSigned(message: String): DescribedSite? {
    val read = verifySelfSigned(message, Kind.SITE) ?: return null
    return readDescriptor(read.payload)?.let { DescribedSite(it, read.key) }
}

/**
 * Joins a server: trades a code for an account (section 3, steps 2 and 3). The keys and then the server's answer
 * are stored before anything else happens, so an app that dies does not waste the code.
 */
internal class Enrolling(private val registry: Registry, private val about: AboutDevice, private val app: String) {
    private val phone get() = registry.phone
    private val one = Mutex()

    /** The row that comes back has what the server granted. [accepted] is the new key to which the person said yes. */
    suspend fun enrol(link: EnrolmentLink, accepted: NewKey?): EnrolmentRow = one.withLock {
        // The code must not leave this phone before somebody has said which server it is for.
        if (link.fingerprint.isEmpty()) throw DeviceError(Code.NOT_COMPARED)
        if (begun(link)?.granted != null) return begin(link)
        // Before anything is stored: a question to which nobody has said yes leaves everything here as it was.
        val site = describe(link, accepted)
        val row = begin(link)
        val granted = try {
            ask(row, site)
        } catch (e: DeviceError) {
            if (!e.isCode(Code.KEY_IN_USE, Code.CANNOT_OPEN)) throw e
            // The code is still good. The server's sealing keys are asked for again in any case.
            if (e.code == Code.KEY_IN_USE) makeKeys(row)
            ask(row, describe(link, accepted))
        }
        registry.grant(row, granted)
    }

    suspend fun get(id: String): EnrolmentRow? = registry.db.read { Tables.enrolments.get(it, id) }

    suspend fun all(): List<EnrolmentRow> = registry.db.read { Tables.enrolments.all(it) }

    /** Drops an enrolment that has not become a person. */
    suspend fun forget(id: String) {
        val row = get(id) ?: return
        registry.db.write { Tables.enrolments.delete(it, id) }
        for (key in listOf(row.requestKey, row.recordKey)) phone.keys.delete(key)
    }

    /**
     * Who the server is that gets the code. Whoever has made a code can name the site of somebody else in it, and this
     * phone would then believe his key in place of the real one, for everybody at that site. So a key that it does not
     * expect there needs the yes of the person, to this site with this very key.
     */
    private suspend fun describe(link: EnrolmentLink, accepted: NewKey?): DescribedSite {
        val site = describeSite(phone, link.url, link.fingerprint)
        val id = site.descriptor.id
        val known = registry.keysAt(id)
        if (!site.isNewTo(known)) return site
        if (accepted?.site != id || accepted.fingerprint != site.key.kid) throw DeviceError(Code.NEW_KEY)
        return DescribedSite(site.descriptor, site.key, instead = known)
    }

    private suspend fun store(row: EnrolmentRow) = registry.db.write { Tables.enrolments.put(it, row) }

    private fun makeKeys(row: EnrolmentRow) {
        phone.keys.createSigningKey(row.requestKey)
        phone.keys.createSigningKey(row.recordKey)
    }

    private suspend fun begun(link: EnrolmentLink): EnrolmentRow? =
        all().find { it.code == link.code && it.fingerprint == link.fingerprint }

    /** Takes up an enrolment with the same code that is not finished, or starts one with new keys. */
    private suspend fun begin(link: EnrolmentLink): EnrolmentRow {
        begun(link)?.let { old -> return old.copy(url = link.url).also { store(it) } }
        for (old in all()) if (phone.now() - old.createdAt > FORGET_AFTER_MS) forget(old.id)
        val id = uuid()
        val fresh = EnrolmentRow(
            id = id,
            url = link.url,
            code = link.code,
            fingerprint = link.fingerprint,
            requestKey = "$id/request",
            recordKey = "$id/record",
            createdAt = phone.now()
        )
        makeKeys(fresh)
        store(fresh)
        return fresh
    }

    private suspend fun ask(row: EnrolmentRow, site: DescribedSite): Granted {
        val (id, name, url) = site.descriptor
        val request = phone.keys.signingKey(row.requestKey)?.jwk
        val record = phone.keys.signingKey(row.recordKey)
        if (request == null || record == null) throw DeviceError(Code.KEYS_UNAVAILABLE)
        val claims = buildJsonObject {
            put("v", 1)
            put("site", id)
            put("code", row.code)
            put("request_kid", request.kid)
            put("record_jwk", record.jwk.toJson())
        }
        val plain = buildJsonObject {
            put("code", row.code)
            put("request_jwk", request.toJson())
            put("enrolment", sign(Kind.ENROL, claims, record))
            put("device", device())
        }
        val sealed = base64url(seal(site.descriptor.seal, plain.toString().utf8()))
        val body = jsonBody(buildJsonObject { put("sealed", sealed) })
        val enrolled = try {
            val client = Client(phone, row.url, id, row.requestKey) { site.office.forRequests() }
            client.send(Request("POST", "/osp/v1/enrol", body)) { answer ->
                // Without this check a network that opens TLS could put its own keys in place of ours.
                val message = answer.json(MOST_ANSWER)["enrolled"].asText()
                val own = mapOf(
                    "site" to id,
                    "j" to answer.j,
                    "request_kid" to request.kid,
                    "record_kid" to record.jwk.kid
                )
                message?.let { verify(it, Kind.ENROLLED, site.key) }?.let { readEnrolled(it, own) }
            }
        } catch (e: DeviceError) {
            // These keys can never be used with this code any more.
            if (e.isCode(Code.CODE_INVALID)) forget(row.id)
            throw e
        }
        return Granted(
            device = (enrolled ?: throw DeviceError(Code.WRONG_SITE)).device,
            account = enrolled.account,
            person = enrolled.name,
            site = id,
            siteName = name,
            siteUrl = safeOrigin(url).orEmpty(),
            siteKey = site.key,
            siteIat = site.descriptor.iat,
            seal = site.descriptor.seal,
            office = site.office,
            instead = site.instead
        )
    }

    private fun device(): JsonObject = buildJsonObject {
        put("platform", PLATFORM)
        put("os", about.os)
        put("app", app)
        put("model", about.model)
    }
}
