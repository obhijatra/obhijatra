// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import io.github.obhijatra.app.sync.device.phone.isInsideOffice
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import okhttp3.ConnectionPool
import okhttp3.HttpUrl
import okhttp3.OkHttpClient

/** Shorter than servers and mobile networks keep a silent connection, so that a dead one is not used again. */
private const val KEEP_SECONDS = 30L
private const val KEPT_CONNECTIONS = 2

/** More sites inside offices than anybody uses on one phone. */
private const val KEPT_OFFICES = 4

/**
 * Chooses the client for an address, and with it the connections and TLS sessions that may be used again. Each has a
 * pool and a cache of sessions of its own, because both skip the check of the certificate.
 *
 * - The [general] one believes whom the system believes. It serves every address outside an office, whatever a site
 *   has named: there the name in the certificate says who the server is.
 * - Inside an office there is one for each site and list of authorities. With another list, or for another site at the
 *   same address, everything starts anew.
 */
internal class Clients(private val networkId: () -> String, private val first: () -> OkHttpClient) {
    private var general: OkHttpClient? = null
    private val offices = LinkedHashMap<OfficeAuthorities, OkHttpClient>(KEPT_OFFICES, 0.75f, true)
    private var network = ""

    /** Takes a while the first time, so not for the main thread. */
    @Synchronized
    fun forAddress(address: HttpUrl, office: OfficeAuthorities): OkHttpClient {
        val here = networkId()
        if (here != network) leaveNetwork()
        network = here
        val everywhere = general ?: first().withOwnPool().build().also { general = it }
        if (!address.isHttps || !isInsideOffice(address.host)) return everywhere
        return offices[office] ?: everywhere.forOffice(office).also {
            offices[office] = it
            if (offices.size > KEPT_OFFICES) offices.remove(offices.keys.first())?.connectionPool?.evictAll()
        }
    }

    /** Connections made on one network would hang or fail on another. */
    private fun leaveNetwork() {
        (offices.values + listOfNotNull(general)).forEach { it.connectionPool.evictAll() }
        offices.clear()
        general = general?.withOwnPool()?.build()
    }

    private fun OkHttpClient.withOwnPool() =
        newBuilder().connectionPool(ConnectionPool(KEPT_CONNECTIONS, KEEP_SECONDS, TimeUnit.SECONDS))

    private fun OkHttpClient.forOffice(office: OfficeAuthorities): OkHttpClient {
        val trust = OfficeTrust(checkNotNull(x509TrustManager), SiteAuthorities(office.certificates))
        val tls = SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), null) }
        return withOwnPool().sslSocketFactory(tls.socketFactory, trust).build()
    }
}
