// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.runtime.Immutable
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.reasonWords
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.sync.device.vault.RecordSummary

/** How far a finished record has come: on its way, refused until a person decides, or signed for by the server. */
enum class Stage { WAITING, ATTENTION, SENT }

/** What the office made of a record that was sent. */
enum class Review {
    NONE,
    HAS_ISSUES,
    APPROVED,
    REJECTED;

    companion object {
        /** From the server's word for it. "received" says no more than that the record was sent. */
        fun of(code: String): Review = entries.find { it.name.lowercase() == code } ?: NONE
    }
}

/**
 * A finished record.
 *
 * @property title null when it cannot be read any more.
 * @property form null when the phone does not have the form any more.
 * @property reason why it waits longer, needs attention or was put aside by the server; "" if nothing is wrong.
 * @property arrived how many bytes of [size] the server has.
 * @property onTheWay its bytes are being sent at this moment.
 * @property nextTry when it is tried again; 0 means at the next chance.
 * @property byHand the form is sent only when the person says so.
 * @property hasLargeFile a file of it is still to be sent that is large enough to wait for Wi-Fi.
 * @property corrected a finished correction has taken its place.
 */
@Immutable
data class RecordItem(
    val id: String,
    val title: String?,
    val form: FormName?,
    val stage: Stage,
    val finishedAt: Long,
    val sentAt: Long = 0,
    val reason: String = "",
    val arrived: Long = 0,
    val size: Long = 0,
    val onTheWay: Boolean = false,
    val nextTry: Long = 0,
    val byHand: Boolean = false,
    val hasLargeFile: Boolean = false,
    val review: Review = Review.NONE,
    val corrected: Boolean = false
)

/** What to call a record of which null was read instead of its title. */
internal fun Context.titleOf(title: String?): String = title ?: words(R.string.collect_damaged_record)

/** Its title for the screens, which say in their own words that one cannot be read any more. */
internal val RecordSummary.name: String? get() = title.takeUnless { damaged }

/**
 * How far a record has come, in words.
 *
 * @property note what to know or to do about it; "" if nothing.
 * @property share from 0 to 1 while a part of it has arrived.
 */
internal data class RecordLine(val state: RecordState, val text: String, val note: String, val share: Float? = null)

internal fun Context.recordLine(r: RecordItem, s: Sending, now: Long): RecordLine {
    val reason = reasonWords(r.reason, waiting = r.stage == Stage.WAITING)
    return when (r.stage) {
        Stage.SENT -> RecordLine(RecordState.SENT, words(R.string.collect_state_sent), reason)
        Stage.ATTENTION -> RecordLine(RecordState.ATTENTION, words(R.string.collect_state_attention), reason)
        Stage.WAITING -> onItsWay(r, s, reason, now)
    }
}

private fun Context.onItsWay(r: RecordItem, s: Sending, reason: String, now: Long): RecordLine {
    val share = if (r.size > 0 && r.arrived > 0) r.arrived.toFloat() / r.size else null
    val amount = arrived(r)
    if (r.onTheWay) {
        val note = if (share == null) "" else amount
        return RecordLine(RecordState.SENDING, words(R.string.collect_state_sending), note, share)
    }
    val already = if (share == null) "" else words(R.string.collect_already_there, "amount" to amount)
    val note = listOf(already, reason).filter { it.isNotEmpty() }.joinToString(" ")
    val offline = s.connection == Connection.OFFLINE
    val text = when {
        r.byHand && share == null -> words(R.string.collect_state_by_hand)

        offline -> words(R.string.collect_state_offline)

        s.connection == Connection.WEAK -> words(R.string.collect_state_weak)

        r.nextTry > now -> words(R.string.collect_state_later, "time" to formats.time(r.nextTry))

        // The office sees the record only when the last file is there.
        share != null ->
            words(if (s.filesHeld && r.hasLargeFile) R.string.collect_state_wifi else R.string.collect_state_files)

        else -> words(R.string.collect_state_waiting)
    }
    val waitsForLine = offline && !(r.byHand && share == null)
    return RecordLine(if (waitsForLine) RecordState.OFFLINE else RecordState.WAITING, text, note, share)
}

/** "1.2 MB of 4.8 MB". */
internal fun Context.arrived(r: RecordItem): String = words(
    R.string.collect_part_of,
    "part" to formats.bytes(r.arrived),
    "whole" to formats.bytes(r.size)
)

/** For a record that was sent, what the office decided says more than that it was sent. */
internal fun Context.reviewLine(review: Review): Standing = when (review) {
    Review.NONE -> Standing(RecordState.SENT, words(R.string.collect_state_sent))
    Review.HAS_ISSUES -> Standing(RecordState.HAS_ISSUES, words(R.string.collect_review_has_issues))
    Review.APPROVED -> Standing(RecordState.APPROVED, words(R.string.collect_review_approved))
    Review.REJECTED -> Standing(RecordState.REJECTED, words(R.string.collect_review_rejected))
}
