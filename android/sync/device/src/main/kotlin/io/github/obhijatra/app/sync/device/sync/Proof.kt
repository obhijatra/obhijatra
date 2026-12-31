// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.BadJsonException
import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.verifyAny
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.BAD_PAGE
import io.github.obhijatra.app.sync.device.vault.PersonRow

// Which answers of a server a phone believes. TLS is not enough: some offices open it on the way.

internal class SignedPage(val page: Page, val signedBy: Jwk)

/**
 * Reads a page if the site made exactly this one for this request of this device. [j] is that of the request, and
 * [header] is what the answer says in "Obhijatra-Page".
 */
internal fun believePage(known: PersonRow, j: String, header: String, body: ByteArray): SignedPage {
    val read = verifyAny(header, Kind.PAGE, known.siteKeys) ?: throw DeviceError(BAD_PAGE)
    val expected = mapOf("sha256" to sha256(body), "j" to j, "device" to known.device)
    if (expected.any { (name, value) -> read.payload[name].asText() != value }) throw DeviceError(BAD_PAGE)
    val page = try {
        readPage(parseStrictObject(body))
    } catch (_: BadJsonException) {
        null // Signed, but not a page.
    }
    if (page?.site != known.site || page.device != known.device) throw DeviceError(BAD_PAGE)
    return SignedPage(page, read.key)
}

/**
 * Reads a receipt if the site signed it for exactly this manifest, sent by this device. Null for anything else.
 * [packageId] and [hash] are those of the package that was sent. The key of a later enrolment at the same site
 * counts here too: the old one may have been stolen or lost, and the outbox of this device still has to be
 * handed in.
 */
internal fun believeReceipt(known: PersonRow, packageId: String, hash: String, message: String): Receipt? {
    val read = verifyAny(message, Kind.RECEIPT, known.siteKeys + known.laterKeys) ?: return null
    return readReceipt(read.payload, known.site)
        ?.takeIf { it.device == known.device && it.packageId == packageId && it.manifest == hash }
}
