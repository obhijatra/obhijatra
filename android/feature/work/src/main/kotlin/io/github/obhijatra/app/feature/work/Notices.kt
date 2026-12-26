// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import kotlin.math.ceil
import kotlin.math.roundToInt

/**
 * What the person should know before they go on.
 *
 * @property refused why the server does not accept this phone any more ("device_revoked"), or "".
 * @property movedTo the new address of the server, or "".
 * @property clockWrong this phone's clock is wrong by days.
 * @property appTooOld the organisation asks for a newer version of the app.
 * @property keysChanged a form whose keys the server has changed, or null.
 * @property mostDaysOffline after so many days without the server the store stays closed; 0 for no limit.
 * @property leastDigits how long a PIN has to be if this person's is shorter, or null.
 * @property freeBytes how much room is left for the app, or null while nobody knows.
 * @property earlier something is left from before the person joined again, and they have not decided about it.
 * @property leftover records of somebody who no longer uses this phone are still being sent.
 */
@Immutable
data class Warnings(
    val refused: String = "",
    val movedTo: String = "",
    val clockWrong: Boolean = false,
    val appTooOld: Boolean = false,
    val keysChanged: String? = null,
    val mostDaysOffline: Int = 0,
    val leastDigits: Int? = null,
    val freeBytes: Long? = null,
    val earlier: Boolean = false,
    val leftover: Boolean = false
)

/** @property closable the person may put it away; it comes back when the app is opened the next time. */
internal data class Notice(
    val id: String,
    val tone: Tone,
    val heading: String,
    val text: String,
    val action: String? = null,
    val place: WorkPlace? = null,
    val closable: Boolean = false
)

/** Less room than this, and the next few photos may not fit. */
private const val LITTLE_ROOM = 150_000_000L
private const val DAY = 86_400_000L

/** The most pressing one first. */
internal fun Context.notices(w: Warnings, s: Sending, now: Long): List<Notice> = listOfNotNull(
    refused(w.refused),
    moved(w.movedTo, everythingIsSent = s.unsent == 0 && s.drafts == 0),
    Notice(
        "clock",
        Tone.WARNING,
        words(R.string.collect_clock_wrong),
        words(R.string.collect_clock_wrong_text),
        words(R.string.android_phone_settings),
        WorkPlace.PhoneClock
    ).takeIf { w.clockWrong },
    Notice(
        "update",
        Tone.WARNING,
        words(R.string.collect_update_needed),
        words(R.string.collect_update_needed_text),
        words(R.string.collect_update_look),
        WorkPlace.NewVersion
    ).takeIf { w.appTooOld },
    w.keysChanged?.let {
        Notice(
            "keys",
            Tone.WARNING,
            words(R.string.collect_keys_changed),
            words(R.string.collect_keys_changed_text),
            words(R.string.collect_keys_compare),
            WorkPlace.Keys(it)
        )
    },
    offlineForLong(w, s, now),
    w.leastDigits?.let {
        Notice(
            "pin",
            Tone.WARNING,
            words(R.string.collect_pin_short),
            words(R.string.collect_pin_short_text, "n" to it),
            words(R.string.collect_pin_change),
            WorkPlace.ChangePin
        )
    },
    w.freeBytes?.takeIf { it < LITTLE_ROOM }?.let {
        Notice(
            "room",
            Tone.WARNING,
            words(R.string.collect_little_room),
            words(R.string.collect_little_room_text, "size" to formats.bytes(it)),
            words(R.string.android_phone_settings),
            WorkPlace.PhoneStorage
        )
    },
    Notice(
        "earlier",
        Tone.INFO,
        words(R.string.collect_earlier),
        words(R.string.collect_earlier_text),
        words(R.string.collect_earlier_look),
        WorkPlace.Earlier
    ).takeIf { w.earlier },
    Notice(
        "leftover",
        Tone.INFO,
        words(R.string.collect_leftover),
        words(R.string.collect_leftover_text),
        closable = true
    ).takeIf { w.leftover }
)

private fun Context.refused(why: String): Notice? {
    val (heading, text) = when (why) {
        "" -> return null

        "device_revoked" ->
            R.string.collect_refused_device_revoked to R.string.collect_refused_device_revoked_text

        "account_disabled" ->
            R.string.collect_refused_account_disabled to R.string.collect_refused_account_disabled_text

        else -> R.string.collect_refused_unknown_device to R.string.collect_refused_unknown_device_text
    }
    return Notice(
        "refused",
        Tone.ERROR,
        words(heading),
        words(text),
        words(R.string.collect_enter_code),
        WorkPlace.Join
    )
}

private fun Context.moved(address: String, everythingIsSent: Boolean): Notice? {
    if (address.isEmpty()) return null
    val text = if (everythingIsSent) R.string.collect_moved_ready_text else R.string.collect_moved_text
    return Notice(
        "moved",
        Tone.WARNING,
        words(R.string.collect_moved),
        words(text, "address" to address),
        words(R.string.collect_enter_code).takeIf { everythingIsSent },
        WorkPlace.Join.takeIf { everythingIsSent }
    )
}

private fun Context.offlineForLong(w: Warnings, s: Sending, now: Long): Notice? {
    if (w.refused.isNotEmpty() || daysLeft(s.lastSync, w.mostDaysOffline, now) == null) return null
    val last = formats.date(s.lastSync + w.mostDaysOffline * DAY)
    return Notice(
        "offline",
        Tone.WARNING,
        words(R.string.collect_offline_long),
        words(R.string.collect_offline_long_text, "date" to last)
    )
}

/** Days left before the store stays closed until the server has been reached; null while that is far off. */
internal fun daysLeft(lastSync: Long, mostDays: Int, now: Long): Int? {
    if (lastSync == 0L || mostDays == 0) return null
    val left = ceil((lastSync + mostDays * DAY - now).toDouble() / DAY).toInt()
    // A fifth of the time, but not less than a day's notice.
    return left.coerceAtLeast(0).takeIf { left <= maxOf(1, (mostDays / 5.0).roundToInt()) }
}

/** Two at once at most: a wall of warnings is read by nobody. */
private const val MOST = 2

@Composable
internal fun Notices(warnings: Warnings, sending: Sending, onGo: (WorkPlace) -> Unit, modifier: Modifier = Modifier) {
    var all by rememberSaveable { mutableStateOf(false) }
    var putAway by rememberSaveable { mutableStateOf(emptyList<String>()) }
    val notices = speaker().notices(warnings, sending, rememberNow()).filter { it.id !in putAway }
    if (notices.isEmpty()) return
    Column(modifier, Arrangement.spacedBy(DsTokens.space8)) {
        for (n in if (all) notices else notices.take(MOST)) {
            DsNotice(
                n.text,
                tone = n.tone,
                heading = n.heading,
                action = n.action,
                onAction = { n.place?.let(onGo) },
                onDismiss = if (n.closable) ({ putAway = putAway + n.id }) else null
            )
        }
        if (!all && notices.size > MOST) {
            QuietButton(words(R.string.collect_notices_more, "n" to notices.size - MOST)) { all = true }
        }
    }
}
