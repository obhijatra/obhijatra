// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext

/**
 * What went wrong and what to do about it, for a code of the device layer ("wrong_pin") or of the server
 * ("too_fast"). A code without words of its own gets an honest general sentence, never the code itself.
 *
 * @param triesAgain the app goes on trying by itself, as it does with sending, and the words may say so. False
 * where nothing happens before somebody presses a button, such as joining a server.
 */
fun Context.errorWords(code: String, triesAgain: Boolean = true): String {
    val pressed = if (triesAgain) null else WHEN_ASKED[code]
    if (pressed != null) return words(pressed)
    return AREAS.firstNotNullOfOrNull { wordsFor(it, code) } ?: words(R.string.errors_unknown)
}

/** The same inside a composable. */
@Composable
@ReadOnlyComposable
fun errorWords(code: String, triesAgain: Boolean = true): String {
    // Read for its own sake: a change of language must draw the text again.
    LocalConfiguration.current
    return LocalContext.current.errorWords(code, triesAgain)
}

/**
 * Why a record waits, needs attention, or is looked at by the office: the reason that the store keeps with it. ""
 * when there is none.
 *
 * @param waiting the record is still on its way and is tried again by itself, whatever the reason: an error of the
 * device layer, or the code with which the server put it off.
 */
fun Context.reasonWords(reason: String, waiting: Boolean): String = when {
    reason.isEmpty() -> ""

    waiting ->
        wordsFor("device", PUT_OFF[reason] ?: reason)
            ?: wordsFor("device_reason", reason)
            ?: words(R.string.device_server_error)

    else -> wordsFor("device_reason", reason) ?: words(R.string.device_reason_unknown)
}

/** The same inside a composable. */
@Composable
@ReadOnlyComposable
fun reasonWords(reason: String, waiting: Boolean): String {
    LocalConfiguration.current
    return LocalContext.current.reasonWords(reason, waiting)
}

/** Where a code is looked up, in this order: several codes stand in both of the first two. */
private val AREAS = listOf("device", "errors", "android_error")

/** Answers of the server that are not in the area "device", or mean something else there: this device has no record. */
private val PUT_OFF = mapOf("too_fast" to "busy", "too_slow" to "busy", "not_found" to "server_error")

/** Codes whose words in the area "device" promise that the app tries again. */
private val WHEN_ASKED = mapOf(
    "no_connection" to R.string.errors_no_connection,
    "server_error" to R.string.errors_internal,
    "busy" to R.string.errors_busy
)
