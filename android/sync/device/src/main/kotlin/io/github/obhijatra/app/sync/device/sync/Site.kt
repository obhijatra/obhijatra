// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.verifyAny
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.OfficeRow
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.Vault

// How a phone follows its server when the server changes its keys or its address (contracts/osp-v1.md, "The site
// item, and changing keys or address").

/** Takes in what the server says about itself. A description that a trusted key did not sign is ignored. */
internal suspend fun learnSite(vault: Vault, message: String) {
    learnAuthorities(vault, message)
    val trusted = vault.personRow().siteKeys
    val read = verifyAny(message, Kind.SITE, trusted) ?: return
    val site = readDescriptor(read.payload)?.takeIf { it.jwk == read.key } ?: return
    vault.changePerson { row ->
        if (site.id != row.site || site.iat < row.siteIat) return@changePerson row
        val announced = safeOrigin(site.url).orEmpty()
        row.copy(siteKeys = keysAfter(site, row.siteKeys), seal = site.seal, announced = announced, siteIat = site.iat)
    }
    vault.shareSiteKeys()
}

private fun OfficeRow.after(site: SiteDescriptor) =
    copy(keys = keysAfter(site, keys), iat = site.iat, authorities = site.tls)

/** The keys to trust after [site], a description that one of the [known] ones has signed. */
private fun keysAfter(site: SiteDescriptor, known: List<Jwk>): List<Jwk> = when {
    site.nextJwk != null -> listOf(site.jwk, site.nextJwk).distinct()

    // The change was called off. When it is the new key that signed, forgetOldKey() ends the change.
    site.jwk == known.first() -> listOf(site.jwk)

    else -> known
}

/** Once the new key has signed a page, the old one is worth nothing any more. */
internal suspend fun forgetOldKey(vault: Vault, signedBy: Jwk) {
    val now = vault.personRow()
    // Nearly always there is only one.
    if (now.siteKeys.size > 1) vault.changePerson { it.copy(siteKeys = keysWithout(it.siteKeys, signedBy)) }
    if (now.office.keys.size > 1) vault.changeOffice { it.copy(keys = keysWithout(it.keys, signedBy)) }
}

/** [known] without the old key, if [signedBy] is the one that was to take its place. */
private fun keysWithout(known: List<Jwk>, signedBy: Jwk) =
    if (known.size > 1 && known.last() == signedBy) listOf(signedBy) else known

/**
 * Takes in which authorities the site has made itself, for every enrolment at this site on this phone. Whoever has
 * brought the [message] says nothing about it: it counts if a key that may name them has signed it, and if it is not
 * older than what is known. Otherwise somebody in between could bring back an authority from the past.
 */
private suspend fun learnAuthorities(vault: Vault, message: String) {
    val site = vault.personRow().site
    vault.changeOffice { known ->
        val read = verifyAny(message, Kind.SITE, known.keys)
        val now = read?.let { readDescriptor(it.payload) }?.takeIf { it.jwk == read.key && it.id == site }
        if (now == null || now.iat < known.iat) known else known.after(now)
    }
}

/**
 * Nobody vouches for whoever answers at [url], the server's address or the one that it has announced. The server may
 * have made a new authority, so this asks him for the description of the site once, over a connection that cannot be
 * checked. True if that names authorities that were not known, so that it is worth trying again.
 */
internal suspend fun askForAuthorities(vault: Vault, url: String): Boolean {
    val before = vault.personRow().office.forRequests()
    learnAuthorities(vault, askUnchecked(vault.phone, url) ?: return false)
    return vault.personRow().office.forRequests() != before
}

/** True if the server that answered is the one this person joined. */
internal fun PersonRow.isHome(hello: Hello): Boolean =
    hello.site == site && (siteKeys + laterKeys).any { it.kid in hello.fingerprints }

/** The address to which the office has moved since the person joined, or null. */
internal val PersonRow.movedTo: String?
    get() = announced.takeIf { it.isNotEmpty() && it != url && it != firstUrl }

/** What came of looking for the server at the address that it has announced. */
internal enum class Followed {
    /** There is no other address, or the server does not answer there yet. */
    NONE,

    /** It is there, and from now on that is its address. */
    DONE,

    /** Nobody vouches for whoever answers there. It may be the server with a new authority, or a stranger. */
    CERTIFICATE_UNKNOWN
}

/**
 * Goes over to the server's new address once the server really answers there. Until then the old one is used, and
 * this is asked again at the next check of the connection.
 */
internal suspend fun followSite(vault: Vault, client: Client): Followed {
    val address = vault.personRow().movedTo ?: return Followed.NONE
    val hello = try {
        sayHello(vault.phone, address, PROBE_TIMEOUT_MS, vault.personRow().office.forRequests())
    } catch (e: DeviceError) {
        return if (e.code == Code.CERTIFICATE_UNKNOWN) Followed.CERTIFICATE_UNKNOWN else Followed.NONE
    }
    // From now on this is the address of which a change is news.
    vault.changePerson { row ->
        if (row.movedTo == address && row.isHome(hello)) row.copy(url = address, firstUrl = address) else row
    }
    client.url = vault.personRow().url
    return if (client.url == address) Followed.DONE else Followed.NONE
}
