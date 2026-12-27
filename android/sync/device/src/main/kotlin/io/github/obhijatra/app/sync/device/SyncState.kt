// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import io.github.obhijatra.app.sync.device.stability.Connection

/** How one finished record is getting on that the server does not have yet. */
data class RecordProgress(
    val state: State,
    /** Bytes the server has, and bytes in all. */
    val sent: Long,
    val size: Long,
    /** Why it did not go through last time, or why the server refused it; "" if nothing is wrong. */
    val reason: String,
    /** When it is tried again, by the phone's clock; 0 means at the next chance. */
    val nextAt: Long,
    /** The form is set so that it goes only when the person presses "Send now". */
    val byHand: Boolean,
    /** A large file of it is still to be sent. It is the only thing that ever waits for Wi-Fi. */
    val hasLargeFile: Boolean = false
) {
    enum class State {
        WAITING,

        /** Its bytes are on their way now. */
        SENDING,

        /** The server refused it, and a person must decide. */
        ATTENTION
    }
}

/** Everything screens show about sending and receiving. */
data class SyncState(
    val connection: Connection = Connection.CHECKING,
    val activity: Activity = Activity.IDLE,
    val locked: Boolean = true,
    /** Finished records that the server does not have yet, those that need attention included. */
    val unsent: Int = 0,
    val attention: Int = 0,
    val drafts: Int = 0,
    /** By record ID, for every unsent record. */
    val progress: Map<String, RecordProgress> = emptyMap(),
    /** Files that forms still lack. Known only while the store is open. */
    val formFilesMissing: Int = 0,
    /** One of them is a large one. */
    val largeFormFileMissing: Boolean = false,
    /** Large files, of records and of forms, wait for another network than the one the phone is on now. */
    val holdsLargeFiles: Boolean = false,
    /** When everything was last exchanged without a fault, by the phone's clock; 0 for never. */
    val lastSync: Long = 0,
    /** What went wrong last time; null after a success. */
    val error: DeviceError.Code? = null,
    /** When the next try after a failure is due, by the phone's clock; 0 if none is planned. */
    val nextTry: Long = 0,
    /** Set when this phone's clock is wrong by days: the phone's clock minus the server's. */
    val clockSkewMs: Long? = null,
    /**
     * No news from the server for longer than the administrator allows. The store does not open again before there
     * are; "Send now" fetches them, also while it is locked.
     */
    val offlineTooLong: Boolean = false,
    /**
     * Not "" while the server does not accept this device any more, and why: "unknown_device", "device_revoked" or
     * "account_disabled". Finished records are still sent. A new code connects the person again.
     */
    val refused: String = "",
    /** This app is too old to begin new records. */
    val updateNeeded: Boolean = false,
    /**
     * Forms for which the server names other keys than the person has accepted; see FormSummary.question. Known only
     * while the store is open.
     */
    val keysChanged: List<String> = emptyList()
) {
    enum class Activity { IDLE, CHECKING, SENDING, RECEIVING }
}
