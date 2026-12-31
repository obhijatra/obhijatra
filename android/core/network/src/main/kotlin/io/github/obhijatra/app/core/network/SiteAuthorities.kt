// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import java.security.GeneralSecurityException
import java.security.cert.CertPathValidator
import java.security.cert.CertificateFactory
import java.security.cert.PKIXParameters
import java.security.cert.TrustAnchor
import java.security.cert.X509Certificate
import java.security.interfaces.ECPublicKey
import java.security.interfaces.RSAPublicKey
import java.util.Base64

/** Of the authorities that a site names, so many count, and none that is larger (contracts/osp-v1.md, section 3). */
private const val MOST_AUTHORITIES = 4
private const val LARGEST = 8 * 1024

/** The server's own certificate and those between it and the authority. */
private const val LONGEST_CHAIN = 4

private const val SMALLEST_RSA = 2048
private const val SMALLEST_EC = 256

/** The place in the key usage that lets a server show who it is. */
private const val SIGNS_DATA = 0

/** What a certificate may be made for: showing who a server is, or anything. */
private val forServers = setOf("1.3.6.1.5.5.7.3.1", "2.5.29.37.0")

/** SHA-256, SHA-384 and SHA-512, with ECDSA and with RSA. */
private val strongSignatures = setOf(
    "1.2.840.10045.4.3.2",
    "1.2.840.10045.4.3.3",
    "1.2.840.10045.4.3.4",
    "1.2.840.113549.1.1.11",
    "1.2.840.113549.1.1.12",
    "1.2.840.113549.1.1.13"
)

/**
 * The authorities that a site has made and named itself.
 *
 * This does not hand them to the system as if they were its own. Android's check takes whatever is known to it as
 * given: it looks neither at the dates nor at the limits of an authority at the top, and from Android 17 on it may
 * ask for entries in public logs, which no office can have. Here the authority is itself a part of the chain that is
 * checked by the rules of RFC 5280, below nothing but its bare name and key. So its dates, its limits and the number
 * of authorities that it allows count like those of every other certificate.
 */
internal class SiteAuthorities(listed: List<String>) {
    private val authorities = listed.take(MOST_AUTHORITIES).mapNotNull(::read).filter(::isAuthority)

    /**
     * True if [chain], the server's own certificate first, ends in one of these authorities and every certificate in
     * it may do what it does there. The name of the server is checked by whoever has asked for it.
     */
    fun vouchFor(chain: List<X509Certificate>): Boolean = authorities.any { top ->
        val upTo = chain.indexOfFirst { it.issuerX500Principal == top.subjectX500Principal }
        upTo in 0 until LONGEST_CHAIN && isGood(chain.take(upTo + 1), top)
    }

    private fun isGood(chain: List<X509Certificate>, top: X509Certificate): Boolean {
        val own = chain.first()
        // An authority is no server, also not when it shows itself.
        if (isAuthority(own) || own.keyUsage?.getOrNull(SIGNS_DATA) == false) return false
        val whole = chain + top
        return whole.all { isForServers(it) && isStrong(it) } && isWhole(whole, top)
    }

    /** Signatures, dates, limits, who may sign, how many may stand below each other, and rules unknown to this app. */
    private fun isWhole(chain: List<X509Certificate>, top: X509Certificate): Boolean = isTrue {
        val start = TrustAnchor(top.subjectX500Principal, top.publicKey, null)
        val rules = PKIXParameters(setOf(start)).apply { isRevocationEnabled = false }
        CertPathValidator.getInstance("PKIX").validate(certificates().generateCertPath(chain), rules)
        true
    }

    /** Null for whatever is not exactly one certificate: the reader itself would pass over what follows it. */
    private fun read(listed: String): X509Certificate? {
        var read: X509Certificate? = null
        isTrue {
            val bytes = Base64.getUrlDecoder().decode(listed.take(2 * LARGEST))
            val one = certificates().generateCertificate(bytes.inputStream()) as? X509Certificate
            read = one?.takeIf { bytes.size <= LARGEST && it.encoded.contentEquals(bytes) }
            read != null
        }
        return read
    }

    private fun certificates() = CertificateFactory.getInstance("X.509")

    private fun isAuthority(it: X509Certificate) = it.basicConstraints >= 0

    private fun isForServers(it: X509Certificate) = isTrue { it.extendedKeyUsage?.any(forServers::contains) ?: true }

    private fun isStrong(it: X509Certificate): Boolean {
        val isLongEnough = when (val key = it.publicKey) {
            is ECPublicKey -> key.params.order.bitLength() >= SMALLEST_EC
            is RSAPublicKey -> key.modulus.bitLength() >= SMALLEST_RSA
            else -> false
        }
        return isLongEnough && it.sigAlgOID in strongSignatures
    }

    /**
     * What cannot be read is not good. Java's own check throws more than it says: some addresses against some limits
     * end in an ArrayIndexOutOfBoundsException.
     */
    private inline fun isTrue(check: () -> Boolean): Boolean = try {
        check()
    } catch (_: GeneralSecurityException) {
        false
    } catch (_: RuntimeException) {
        false
    }
}
