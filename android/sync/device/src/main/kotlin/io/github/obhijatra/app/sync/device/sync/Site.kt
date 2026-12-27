// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.verifyAny
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.Vault

// How a phone follows its server when the server changes its keys or its address (contracts/osp-v1.md, "The site
// item, and changing keys or address").

/** Takes in what the server says about itself. A description that a trusted key did not sign is ignored. */
internal suspend fun learnSite(vault: Vault, message: String) {
    val trusted = vault.personRow().siteKeys
    val read = verifyAny(message, Kind.SITE, trusted) ?: return
    val site = readDescriptor(read.payload)?.takeIf { it.jwk == read.key } ?: return
    vault.changePerson { row ->
        if (site.id != row.site || site.iat < row.siteIat) return@changePerson row
        val keys = when {
            site.nextJwk != null -> listOf(site.jwk, site.nextJwk).distinct()

            // The change was called off. When it is the new key that signed, forgetOldKey() ends the change.
            site.jwk == row.siteKeys.first() -> listOf(site.jwk)

            else -> row.siteKeys
        }
        val announced = safeOrigin(site.url).orEmpty()
        row.copy(siteKeys = keys, seal = site.seal, announced = announced, siteIat = site.iat)
    }
    vault.shareSiteKeys()
}

/** Once the new key has signed a page, the old one is worth nothing any more. */
internal suspend fun forgetOldKey(vault: Vault, signedBy: Jwk) = vault.changePerson { row ->
    if (row.siteKeys.size > 1 && row.siteKeys.last() == signedBy) row.copy(siteKeys = listOf(signedBy)) else row
}

/** True if the server that answered is the one this person joined. */
internal fun PersonRow.isHome(hello: Hello): Boolean =
    hello.site == site && (siteKeys + laterKeys).any { it.kid in hello.fingerprints }

/** The address to which the office has moved since the person joined, or null. */
internal val PersonRow.movedTo: String?
    get() = announced.takeIf { it.isNotEmpty() && it != url && it != firstUrl }

/**
 * Goes over to the server's new address once the server really answers there. Until then the old one is used, and
 * this is asked again at the next check of the connection. True if the address has changed.
 */
internal suspend fun followSite(vault: Vault, client: Client): Boolean {
    val address = vault.personRow().movedTo ?: return false
    val hello = try {
        sayHello(vault.phone, address, PROBE_TIMEOUT_MS)
    } catch (_: DeviceError) {
        return false
    }
    // From now on this is the address of which a change is news.
    vault.changePerson { row ->
        if (row.movedTo == address && row.isHome(hello)) row.copy(url = address, firstUrl = address) else row
    }
    client.url = vault.personRow().url
    return client.url == address
}
