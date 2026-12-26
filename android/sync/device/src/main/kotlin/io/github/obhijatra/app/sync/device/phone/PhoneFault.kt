// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

/** A fault of the phone itself. The layer above turns it into its own error, with wording for people. */
class PhoneFault(val code: Code, cause: Throwable? = null) : Exception(code.name, cause) {
    enum class Code {
        STORAGE_FULL,

        /** The database cannot be read or written: damaged files, or their key is gone. */
        STORAGE_UNAVAILABLE,

        /** The key store keeps failing, also after several tries. */
        KEYS_UNAVAILABLE
    }
}
