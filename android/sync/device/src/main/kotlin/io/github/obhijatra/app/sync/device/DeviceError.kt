// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import java.io.IOException

/**
 * Everything that can go wrong below the screens. It is an IOException so that a stream over a stored file
 * may throw it to whoever reads: a player, an image decoder, the form engine.
 */
class DeviceError(val code: Code, val facts: ErrorFacts = ErrorFacts(), cause: Throwable? = null) :
    IOException(code.key, cause) {

    enum class Code {
        // Opening the encrypted store
        LOCKED,
        WRONG_PIN,
        PIN_WAIT,
        PIN_LOCKED,
        PIN_TOO_SHORT,
        PIN_TOO_SIMPLE,
        OFFLINE_TOO_LONG,

        // Storage
        STORAGE_FULL,
        STORAGE_UNAVAILABLE,
        KEYS_UNAVAILABLE,
        APP_TOO_OLD,
        DAMAGED,
        NOT_FOUND,
        OPEN_ELSEWHERE,

        // Connection
        NO_CONNECTION,

        /** The phone keeps the app from the server until the person allows it to use the network they are both in. */
        LOCAL_NETWORK_CLOSED,

        /** Something answers, but the phone does not take it for the server: a wrong date, or an unknown authority. */
        CERTIFICATE_REFUSED,

        /**
         * Something answers at an address inside an office, and nobody vouches for it: the server has a new authority,
         * or this is another network that uses the same address.
         */
        CERTIFICATE_UNKNOWN,
        SERVER_ERROR,
        BUSY,
        REFUSED,

        // Joining a server
        BAD_LINK,
        BAD_CODE,
        CODE_INVALID,
        TOO_MANY_ATTEMPTS,
        NOT_SUPPORTED,
        WRONG_SITE,
        NOT_COMPARED,

        /** A site that this phone knows comes with a key that nobody has announced; see [FoundSite.newKey]. */
        NEW_KEY,
        KEY_IN_USE,
        CANNOT_OPEN,

        // The server refuses this device
        BAD_SIGNATURE,
        UNKNOWN_DEVICE,
        DEVICE_REVOKED,
        ACCOUNT_DISABLED,
        NONCE_EXPIRED,

        // The server's answers do not hold up
        BAD_PAGE,
        BAD_RECEIPT,
        FILE_DAMAGED,

        // Forms and records
        FORM_NOT_READY,
        FORM_CLOSED,
        KEYS_NOT_ACCEPTED,
        UPDATE_NEEDED,
        EDIT_NOT_ALLOWED,
        RECORD_TOO_LARGE,
        FILE_TOO_LARGE,
        TOO_MANY_FILES,
        BAD_FILE_NAME,
        FILE_MISSING,
        NOT_A_DRAFT,
        UNSENT_RECORDS,

        // A fault in this app
        UNEXPECTED;

        /** The name under which the contracts, the web app and the wording know it, such as "wrong_pin". */
        val key: String = name.lowercase()
    }
}

data class ErrorFacts(
    /** Milliseconds until it makes sense to try again. */
    val waitMs: Long? = null,
    /** Tries left before the store locks. */
    val triesLeft: Int? = null,
    /** HTTP status, 0 when there was no answer. */
    val status: Int? = null,
    /** The server's own code for a refusal. */
    val reason: String? = null
)

fun Throwable.isCode(vararg codes: DeviceError.Code): Boolean = this is DeviceError && code in codes

/** The code to show for any error. */
val Throwable.deviceCode: DeviceError.Code
    get() = (this as? DeviceError)?.code ?: DeviceError.Code.UNEXPECTED
