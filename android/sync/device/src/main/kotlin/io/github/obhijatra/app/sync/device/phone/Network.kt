// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import kotlinx.coroutines.flow.StateFlow

/** What the system says about the connection. Whether it is good enough to send is measured; see stability. */
interface Network {
    val facts: StateFlow<NetworkFacts>

    /**
     * Whether the phone keeps the app from this host until the person allows it, as Android does since version 17
     * with every host in the network that the phone itself is in. To be asked only after a request has failed: an
     * address says too little to refuse anything beforehand.
     */
    suspend fun keepsAppFrom(host: String): Boolean = false
}

data class NetworkFacts(
    val offline: Boolean,
    /** True on mobile data and on Wi-Fi that somebody pays for by the byte. */
    val metered: Boolean,
    /** Changes whenever the phone moves to another network; "" while there is none. */
    val id: String
)
