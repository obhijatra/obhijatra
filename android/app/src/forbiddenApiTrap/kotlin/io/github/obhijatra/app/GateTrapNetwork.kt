// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app

import java.net.HttpURLConnection
import java.net.URL

/**
 * Seeded trap (test plan TM-11; tools/ci/gate_traps.sh, mode forbiddenApi). Compiled only into the made-up gatetrap
 * build type, never into debug or release, and never called: the forbidden-API gate must refuse it.
 */
internal object GateTrapNetwork {
    fun status(address: String): Int = (URL(address).openConnection() as HttpURLConnection).responseCode
}
