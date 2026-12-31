// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.runtime.Immutable
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

// How sending goes, in the words the screens use. What needs the person comes before what goes on by itself, and
// nothing is said to be sent before the server has signed for it.

enum class Connection { CHECKING, OFFLINE, WEAK, FAIR, GOOD }

/**
 * How sending goes for the person who is working.
 *
 * @property active the app is sending at this moment.
 * @property onTheWay records whose bytes are on their way now.
 * @property unsent finished records that the server does not have yet, with those that need [attention].
 * @property formsComing files are missing that forms need.
 * @property formsHeld one of them is a large one that waits for Wi-Fi.
 * @property lastSync when everything was last exchanged without a fault, in milliseconds; 0 for never.
 * @property nextTry when the next try after a failure is due; 0 if none is planned.
 * @property filesHeld large files of records wait for Wi-Fi.
 * @property byHand everything that waits is sent only when the person says so.
 * @property barrier the code of what keeps the app from the server although there may be a network, or null.
 */
@Immutable
data class Sending(
    val connection: Connection = Connection.CHECKING,
    val active: Boolean = false,
    val onTheWay: Int = 0,
    val unsent: Int = 0,
    val attention: Int = 0,
    val drafts: Int = 0,
    val formsComing: Boolean = false,
    val formsHeld: Boolean = false,
    val lastSync: Long = 0,
    val nextTry: Long = 0,
    val filesHeld: Boolean = false,
    val byHand: Boolean = false,
    val barrier: String? = null
) {
    val waiting: Int get() = unsent - attention

    /** Android keeps the app from the network that the phone and the server are both in; the person can allow it. */
    val networkClosed: Boolean get() = barrier == "local_network_closed"
}

/**
 * What came of pressing "Send now". Errors on the way are ordinary and the app tries again by itself, so they are
 * only told to somebody who has asked.
 *
 * @property finished the last press has come to its end.
 * @property error the code of what went wrong with it, or null.
 */
@Immutable
data class SendNow(val busy: Boolean = false, val finished: Boolean = false, val error: String? = null)

/** A state and the words for it. */
internal data class Standing(val state: RecordState, val text: String)

/** Is everything sent? The line at the top of the four main screens. */
internal fun Context.standing(s: Sending): Standing {
    val n = "n" to s.waiting
    val offline = s.connection == Connection.OFFLINE
    return when {
        s.attention > 0 ->
            Standing(RecordState.ATTENTION, words(R.string.collect_line_attention, "n" to s.attention))

        s.onTheWay > 0 && s.active -> Standing(RecordState.SENDING, words(R.string.collect_line_sending, n))

        s.waiting > 0 && offline -> Standing(RecordState.OFFLINE, words(R.string.collect_line_offline_waiting, n))

        s.waiting > 0 -> Standing(RecordState.WAITING, words(R.string.collect_line_waiting, n))

        // Before the first contact there is no form to go on working with.
        offline && s.lastSync > 0 -> Standing(RecordState.OFFLINE, words(R.string.collect_line_offline))

        s.formsHeld && !offline -> Standing(RecordState.WAITING, words(R.string.android_forms_wifi))

        s.formsComing && !offline -> Standing(RecordState.WAITING, words(R.string.collect_line_forms_coming))

        s.lastSync == 0L -> Standing(
            if (offline) RecordState.OFFLINE else RecordState.WAITING,
            words(R.string.collect_line_never)
        )

        else -> Standing(RecordState.SENT, words(R.string.collect_line_sent))
    }
}

/** Why nothing is being sent although something waits. */
internal fun Context.whyWaiting(s: Sending): String = when {
    s.active -> words(R.string.collect_why_sending)
    s.barrier != null -> errorWords(s.barrier)
    s.byHand -> words(R.string.collect_why_by_hand)
    s.connection == Connection.OFFLINE -> words(R.string.collect_why_offline)
    s.connection == Connection.WEAK -> words(R.string.collect_why_weak)
    s.connection == Connection.CHECKING -> words(R.string.collect_why_checking)
    s.filesHeld -> words(R.string.collect_why_wifi)
    s.nextTry > 0 -> words(R.string.collect_why_later, "time" to formats.time(s.nextTry))
    s.connection == Connection.FAIR -> words(R.string.collect_why_fair)
    else -> words(R.string.collect_why_soon)
}
