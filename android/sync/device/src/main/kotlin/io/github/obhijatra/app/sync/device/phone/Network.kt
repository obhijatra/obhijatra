// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import kotlinx.coroutines.flow.StateFlow

/** What the system says about the connection. Whether it is good enough to send is measured; see stability. */
interface Network {
    val facts: StateFlow<NetworkFacts>
}

data class NetworkFacts(
    val offline: Boolean,
    /** True on mobile data and on Wi-Fi that somebody pays for by the byte. */
    val metered: Boolean,
    /** Changes whenever the phone moves to another network; "" while there is none. */
    val id: String
)
