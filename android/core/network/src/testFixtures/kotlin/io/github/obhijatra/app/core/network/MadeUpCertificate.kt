// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import java.io.ByteArrayOutputStream
import java.math.BigInteger
import java.net.InetAddress
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.Signature
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.security.spec.ECGenParameterSpec
import java.text.SimpleDateFormat
import java.util.Base64
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.TimeUnit
import javax.security.auth.x500.X500Principal

/** What a real office server puts into its limits (server/internal/office), addresses of both kinds side by side. */
val officeLimits = listOf("local", "lan", "internal", "home.arpa", "localhost") +
    listOf("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10", "127.0.0.0/8") +
    listOf("fc00::/7", "fe80::/10", "::1/128")

private const val SERVER = "1.3.6.1.5.5.7.3.1"
const val CLIENT_ONLY = "1.3.6.1.5.5.7.3.2"

/** Bits of the key usage. */
const val SIGNS_DATA = 0
const val SIGNS_CERTIFICATES = 5

fun ecKeys(): KeyPair =
    KeyPairGenerator.getInstance("EC").apply { initialize(ECGenParameterSpec("secp256r1")) }.generateKeyPair()

fun rsaKeys(bits: Int): KeyPair = KeyPairGenerator.getInstance("RSA").apply { initialize(bits) }.generateKeyPair()

fun day(fromNow: Long): Date = Date(System.currentTimeMillis() + TimeUnit.DAYS.toMillis(fromNow))

/** What stands in a made-up certificate: also what no honest authority would sign. Null leaves a part out. */
data class Wanted(
    val name: String,
    /** Names and addresses that it is for. */
    val hosts: List<String> = emptyList(),
    val isAuthority: Boolean = false,
    /** How many authorities may stand below this one. */
    val below: Int? = null,
    val usage: Int? = if (isAuthority) SIGNS_CERTIFICATES else SIGNS_DATA,
    val purpose: String? = if (isAuthority) null else SERVER,
    /** The names and ranges that it may speak for. */
    val limits: List<String>? = null,
    val from: Date = day(-1),
    val to: Date = day(30),
    val keys: KeyPair = ecKeys(),
    val hash: String = "SHA256"
)

/** A certificate and its key. */
class MadeUp(val certificate: X509Certificate, val keys: KeyPair) {
    /** As it stands in the description of a site. */
    val listed: String get() = Base64.getUrlEncoder().withoutPadding().encodeToString(certificate.encoded)

    fun signs(wanted: Wanted): MadeUp = make(wanted, certificate.subjectX500Principal, keys)

    companion object {
        /** An authority that has signed itself. */
        fun root(wanted: Wanted): MadeUp = make(wanted, X500Principal("CN=\"${wanted.name}\""), wanted.keys)

        private fun make(wanted: Wanted, issuer: X500Principal, by: KeyPair): MadeUp {
            val kind = "${wanted.hash}with${if (by.private.algorithm == "EC") "ECDSA" else "RSA"}"
            val content = contentOf(wanted, issuer, kind)
            val signature = Signature.getInstance(kind).run {
                initSign(by.private)
                update(content)
                sign()
            }
            val whole = der(SEQUENCE, content, algorithm(kind), der(BITS, byteArrayOf(0), signature))
            val read = CertificateFactory.getInstance("X.509").generateCertificate(whole.inputStream())
            return MadeUp(read as X509Certificate, wanted.keys)
        }
    }
}

/** An office like that of the real server: an authority, one below it with limits, and the server's own. */
class MadeUpOffice(name: String = "Test office", hosts: List<String> = listOf("localhost", "127.0.0.1")) {
    val top = MadeUp.root(Wanted(name, isAuthority = true, below = 1, limits = officeLimits, to = day(7000)))
    val limited = top.signs(
        Wanted("$name, only for this office", isAuthority = true, below = 0, limits = officeLimits, to = day(7000))
    )
    val server = Wanted(name, hosts)
    val chain = chainOf(limited.signs(server))

    /** What the server shows with [own] in place of its certificate. */
    fun chainOf(own: MadeUp) = listOf(own, limited)
}

// ---- As few rules of DER as a certificate needs ----

private const val BOOLEAN = 0x01
private const val INTEGER = 0x02
private const val BITS = 0x03
private const val BYTES = 0x04
private const val OBJECT = 0x06
private const val UTC_TIME = 0x17
private const val LONG_TIME = 0x18
private const val SEQUENCE = 0x30

/** Tags whose meaning depends on where they stand. */
private const val VERSION = 0xa0
private const val EXTENSIONS = 0xa3
private const val PERMITTED = 0xa0
private const val DNS_NAME = 0x82
private const val IP_ADDRESS = 0x87

private val yes = der(BOOLEAN, byteArrayOf(-1))

private fun contentOf(wanted: Wanted, issuer: X500Principal, kind: String): ByteArray = der(
    SEQUENCE,
    der(VERSION, number(2)),
    der(INTEGER, BigInteger(64, java.security.SecureRandom()).add(BigInteger.ONE).toByteArray()),
    algorithm(kind),
    issuer.encoded,
    der(SEQUENCE, time(wanted.from), time(wanted.to)),
    X500Principal("CN=\"${wanted.name}\"").encoded,
    wanted.keys.public.encoded,
    der(EXTENSIONS, der(SEQUENCE, *extensionsOf(wanted).toTypedArray()))
)

private fun extensionsOf(wanted: Wanted): List<ByteArray> = listOfNotNull(
    if (wanted.isAuthority) {
        extension("2.5.29.19", der(SEQUENCE, yes, wanted.below?.let(::number) ?: ByteArray(0)))
    } else {
        null
    },
    wanted.usage?.let { bit ->
        extension("2.5.29.15", der(BITS, byteArrayOf((7 - bit).toByte(), (0x80 shr bit).toByte())))
    },
    wanted.purpose?.let { extension("2.5.29.37", der(SEQUENCE, objectId(it))) },
    if (wanted.hosts.isEmpty()) {
        null
    } else {
        extension("2.5.29.17", der(SEQUENCE, *wanted.hosts.map(::nameOf).toTypedArray()), isCritical = false)
    },
    wanted.limits?.let { limits ->
        val trees = limits.map { der(SEQUENCE, limitOf(it)) }
        extension("2.5.29.30", der(SEQUENCE, der(PERMITTED, *trees.toTypedArray())))
    }
)

private fun extension(id: String, value: ByteArray, isCritical: Boolean = true) =
    der(SEQUENCE, objectId(id), if (isCritical) yes else ByteArray(0), der(BYTES, value))

private fun addressOf(host: String): ByteArray? =
    if (host.all { it.isDigit() || it == '.' } || ':' in host) InetAddress.getByName(host).address else null

private fun nameOf(host: String): ByteArray =
    addressOf(host)?.let { der(IP_ADDRESS, it) } ?: der(DNS_NAME, host.encodeToByteArray())

private fun limitOf(limit: String): ByteArray {
    val address = addressOf(limit.substringBefore('/')) ?: return nameOf(limit)
    val kept = limit.substringAfter('/').toInt()
    val mask = ByteArray(address.size) { i -> (0xff00 shr (kept - 8 * i).coerceIn(0, 8)).toByte() }
    return der(IP_ADDRESS, address, mask)
}

private fun algorithm(kind: String): ByteArray = when (kind) {
    "SHA256withECDSA" -> der(SEQUENCE, objectId("1.2.840.10045.4.3.2"))
    "SHA1withECDSA" -> der(SEQUENCE, objectId("1.2.840.10045.4.1"))
    "SHA256withRSA" -> der(SEQUENCE, objectId("1.2.840.113549.1.1.11"), der(0x05))
    else -> error("no such signature here: $kind")
}

private fun time(at: Date): ByteArray {
    fun written(pattern: String) =
        SimpleDateFormat(pattern, Locale.ROOT).apply { timeZone = TimeZone.getTimeZone("UTC") }.format(at)
    val isLate = written("yyyy").toInt() >= 2050
    val text = written(if (isLate) "yyyyMMddHHmmss'Z'" else "yyMMddHHmmss'Z'")
    return der(if (isLate) LONG_TIME else UTC_TIME, text.encodeToByteArray())
}

private fun number(value: Int) = der(INTEGER, BigInteger.valueOf(value.toLong()).toByteArray())

private fun objectId(dotted: String): ByteArray {
    val parts = dotted.split('.').map(String::toInt)
    val all = ByteArrayOutputStream().apply { write(parts[0] * 40 + parts[1]) }
    for (part in parts.drop(2)) {
        val sevens = generateSequence(part) { it shr 7 }.takeWhile { it > 0 }.toList().ifEmpty { listOf(0) }.reversed()
        sevens.forEachIndexed { i, bits -> all.write((bits and 0x7f) or (if (i < sevens.lastIndex) 0x80 else 0)) }
    }
    return der(OBJECT, all.toByteArray())
}

private fun der(tag: Int, vararg parts: ByteArray): ByteArray {
    val all = ByteArrayOutputStream()
    val size = parts.sumOf { it.size }
    all.write(tag)
    if (size < 0x80) {
        all.write(size)
    } else {
        val bytes = BigInteger.valueOf(size.toLong()).toByteArray().dropWhile { it == 0.toByte() }
        all.write(0x80 or bytes.size)
        bytes.forEach { all.write(it.toInt()) }
    }
    parts.forEach(all::write)
    return all.toByteArray()
}
