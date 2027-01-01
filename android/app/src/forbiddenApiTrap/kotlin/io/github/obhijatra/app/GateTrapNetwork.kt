// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app

import java.net.HttpURLConnection
import java.net.URL

/**
 * A trap (tools/ci/gate_traps.sh, mode forbiddenApi): compiled only into the made-up build type gatetrap and never
 * called. The gate against forbidden calls has to refuse it.
 */
internal object GateTrapNetwork {
    fun status(address: String): Int = (URL(address).openConnection() as HttpURLConnection).responseCode
}
