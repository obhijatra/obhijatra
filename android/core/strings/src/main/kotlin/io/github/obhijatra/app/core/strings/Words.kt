// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.annotation.SuppressLint
import android.content.Context
import androidx.annotation.StringRes
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext

/**
 * The wording of a string resource with its values filled in:
 *
 *     context.words(R.string.collect_part_of, "part" to 3, "whole" to 12)
 *
 * The resources hold ICU messages, so `getString` alone would show the braces. A value is a text, which stays as
 * it is, or a number, which gets the digits and commas of the language.
 */
fun Context.words(@StringRes id: Int, vararg values: Pair<String, Any>): String =
    formats.message(getString(id), mapOf(*values))

/** The same inside a composable. */
@Composable
@ReadOnlyComposable
fun words(@StringRes id: Int, vararg values: Pair<String, Any>): String {
    // Read for its own sake: a change of language must draw the text again.
    LocalConfiguration.current
    return LocalContext.current.words(id, *values)
}

/**
 * The wording for a code that comes from the server or the store: "wrong_pin" in the area "device" is
 * R.string.device_wrong_pin. Null if there are no words for it.
 */
@SuppressLint("DiscouragedApi") // The codes are data, so the resource can only be found by its name.
fun Context.wordsFor(area: String, code: String, vararg values: Pair<String, Any>): String? {
    val home = resources.getResourcePackageName(R.string.common_product_name)
    val id = resources.getIdentifier("${area}_$code", "string", home)
    return if (id == 0) null else words(id, *values)
}
