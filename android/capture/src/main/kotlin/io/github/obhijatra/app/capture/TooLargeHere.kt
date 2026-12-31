// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture

import java.io.IOException

/** The memory of this phone has no room for a file. */
class TooLargeHere(cause: Throwable? = null) : IOException("this phone has too little memory for this file", cause)

/**
 * Does something for which a whole file has to be in memory. Having no room for it is a failure like any other and not
 * the end of the app: what did not fit was never there, so everything else goes on as before.
 */
@Throws(TooLargeHere::class)
inline fun <T> ifItFits(work: () -> T): T = try {
    work()
} catch (e: OutOfMemoryError) {
    throw TooLargeHere(e)
}
