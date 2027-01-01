// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import java.net.Socket
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.Date
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLEngine
import javax.net.ssl.SSLSocketFactory
import javax.net.ssl.X509ExtendedTrustManager
import javax.net.ssl.X509TrustManager
import okhttp3.OkHttpClient

/**
 * TLS that believes whom [trust] believes. Each time it is a new one, which has no sessions yet: one that goes on shows
 * no certificate any more, so nobody would be asked whether to believe it.
 */
internal fun newTls(trust: X509TrustManager): SSLSocketFactory =
    SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), null) }.socketFactory

/** A client like this one that also believes the authorities of the site of this [office]. */
internal fun OkHttpClient.believing(office: OfficeAuthorities): OkHttpClient.Builder {
    val trust = OfficeTrust(checkNotNull(x509TrustManager), SiteAuthorities(office.certificates))
    return newBuilder().sslSocketFactory(newTls(trust), trust)
}

/** Nobody vouches for a certificate: neither the system nor the site. Its dates are not the reason. */
internal class UnknownAuthorityException(cause: CertificateException) : CertificateException("Unknown authority", cause)

/**
 * Decides at an address inside an office whom to believe: a server for which one of the site's own [authorities]
 * vouches, and beside that whomever the system believes. It adds to what the [system] accepts, and takes nothing away
 * from what is checked: a certificate that neither of them accepts ends the connection before anything is said.
 *
 * Lint warns of every such class, and is right to: this is where a mistake would let somebody listen. What it may not
 * do is in OfficeCertificateCases, which run on a computer and on Android.
 */
@Suppress("CustomX509TrustManager")
internal class OfficeTrust(private val system: X509TrustManager, private val authorities: SiteAuthorities) :
    X509ExtendedTrustManager() {

    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String, socket: Socket?) = check(chain) {
        // Android refuses to answer without the socket when an app has rules for single addresses.
        if (system is X509ExtendedTrustManager) {
            system.checkServerTrusted(chain, authType, socket)
        } else {
            system.checkServerTrusted(chain, authType)
        }
    }

    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String, engine: SSLEngine?) =
        check(chain) {
            if (system is X509ExtendedTrustManager) {
                system.checkServerTrusted(chain, authType, engine)
            } else {
                system.checkServerTrusted(chain, authType)
            }
        }

    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) =
        check(chain) { system.checkServerTrusted(chain, authType) }

    private inline fun check(chain: Array<X509Certificate>, askSystem: () -> Unit) {
        if (authorities.vouchFor(chain.asList())) return
        try {
            askSystem()
        } catch (e: CertificateException) {
            val now = Date()
            // A wrong date on the phone, which no other authority would help with.
            if (chain.any { now.before(it.notBefore) || now.after(it.notAfter) }) throw e
            throw UnknownAuthorityException(e)
        }
    }

    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String, socket: Socket?) = noServer()

    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String, engine: SSLEngine?) = noServer()

    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) = noServer()

    private fun noServer(): Nothing = throw CertificateException("This app is no server")

    /** Only a server that asks its clients for certificates needs this. */
    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}
