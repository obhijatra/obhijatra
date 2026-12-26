// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.BAD_CODE
import io.github.obhijatra.app.sync.device.DeviceError.Code.BAD_LINK
import java.net.IDN
import java.text.Normalizer
import kotlin.text.RegexOption.IGNORE_CASE

data class EnrolmentLink(
    /** The server, for example https://survey.example.org. */
    val url: String,
    val code: String,
    /** Of the site's key; empty when the code was typed by hand and nobody has compared it yet. */
    val fingerprint: String
)

private val codePattern = Regex("[0-9A-HJKMNP-TV-Z]{10}")
private val fillers = Regex("[\\s\\p{Z}\\u2010-\\u2015-]")

/**
 * Reads a code as people type it: small letters, hyphens and spaces do not matter, and the letters that the
 * alphabet leaves out count as the digits they look like. Null if it cannot be a code.
 */
fun readCode(typed: String): String? = Normalizer.normalize(typed, Normalizer.Form.NFKC)
    .uppercase()
    .replace(fillers, "")
    .replace('O', '0')
    .replace('I', '1')
    .replace('L', '1')
    .takeIf(codePattern::matches)

/** Shows a code the way the administrator sees it: 7KQ2M-X4T9B. */
fun showCode(code: String): String = "${code.take(5)}-${code.drop(5)}"

private val fragment = Regex("e=([^.]+)\\.([A-Za-z0-9_-]{43})")

/** Reads the link of an enrolment QR code: https://<server>/collect/#e=<code>.<fingerprint> */
fun readLink(link: String): EnrolmentLink {
    val (code, fingerprint) = fragment.matchEntire(link.trim().substringAfter('#', ""))?.destructured
        ?: throw DeviceError(BAD_LINK)
    val url = safeOrigin(link)
    val read = readCode(code)
    if (url == null || read == null) throw DeviceError(BAD_LINK)
    return EnrolmentLink(url, read, fingerprint)
}

/** Reads a server's address and a code typed by hand. */
fun readTyped(server: String, typed: String): EnrolmentLink {
    val code = readCode(typed) ?: throw DeviceError(BAD_CODE)
    val address = server.trim()
    val whole = if (address.startsWith("http://", true) || address.startsWith("https://", true)) "" else "https://"
    return EnrolmentLink(safeOrigin(whole + address) ?: throw DeviceError(BAD_LINK), code, fingerprint = "")
}

// By hand, because Java's own readers of addresses differ between Android and other systems. A name and
// password in front of the host are not part of any address of a server, so they make it unusable.
private val origin =
    Regex("(https?)://(\\[[0-9a-f:.]+]|[^/?#@:\\[\\]\\\\\\s]+)(?::([0-9]{1,5}))?(?:[/?#].*)?", IGNORE_CASE)
private val host = Regex("\\[[0-9a-f:.]+]|[a-z0-9_-]+(\\.[a-z0-9_-]+)*")
private val here = setOf("localhost", "127.0.0.1")
private val usualPorts = mapOf("https" to 443, "http" to 80)

/**
 * Scheme, host and port of an address that may be used for a server, null if it may not. Only HTTPS, except to
 * this same phone: that is for tests.
 */
internal fun safeOrigin(address: String): String? {
    val (scheme, name, port) = origin.matchEntire(address.trim())?.destructured ?: return null
    val how = scheme.lowercase()
    val where = asciiHost(name) ?: return null
    if (how != "https" && where !in here) return null
    val number = port.ifEmpty { null }?.toInt() ?: return "$how://$where"
    if (number !in 1..65_535) return null
    return if (number == usualPorts[how]) "$how://$where" else "$how://$where:$number"
}

/** The host as it goes over the network: a name in Bangla letters becomes "xn--…". */
private fun asciiHost(name: String): String? = try {
    val ascii = if (name.startsWith("[")) name else IDN.toASCII(name, IDN.ALLOW_UNASSIGNED)
    ascii.lowercase().takeIf(host::matches)
} catch (_: IllegalArgumentException) {
    null
}
