// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.provider.Settings
import androidx.core.net.toUri
import io.github.obhijatra.app.feature.work.WorkPlace

/**
 * Leads out of the app, to a page of Android or of the web. False for a place that is
 * [in the app][io.github.obhijatra.app.places.inTheApp], and if the phone has nothing that shows this one.
 */
fun Activity.openOutside(place: WorkPlace): Boolean {
    val intent = when (place) {
        WorkPlace.PhoneClock -> Intent(Settings.ACTION_DATE_SETTINGS)
        WorkPlace.PhoneStorage -> Intent(Settings.ACTION_INTERNAL_STORAGE_SETTINGS)
        WorkPlace.NewVersion -> Intent(Intent.ACTION_VIEW, RELEASES.toUri())
        else -> return false
    }
    return try {
        startActivity(intent)
        true
    } catch (_: ActivityNotFoundException) {
        false
    }
}

/** The text that another app has shared with this one, or null. */
internal fun Intent.sharedText(): String? {
    // From the list of recent apps the same intent comes again, long after it was dealt with.
    val isOld = flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0
    if (action != Intent.ACTION_SEND || isOld) return null
    val text = getCharSequenceExtra(Intent.EXTRA_TEXT) ?: return null
    // Nobody shares more than a message with a link in it, and the whole text is searched for one.
    return text.take(LONGEST_SHARED).toString()
}

private const val LONGEST_SHARED = 10_000
private const val RELEASES = "https://github.com/obhijatra/obhijatra/releases"
