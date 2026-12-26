// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/** What a form is called: by the code of a language ("bn") if it has a [titles] for it, otherwise [name]. */
@Immutable
data class FormName(val name: String, val titles: Map<String, String> = emptyMap())

internal fun FormName.calledIn(language: String): String = titles[language]?.takeIf { it.isNotEmpty() } ?: name

internal fun Context.shown(name: FormName): String = name.calledIn(resources.configuration.locales[0].language)

/** The code by which [FormName.titles] knows it. */
internal val Language.code: String
    get() = when (this) {
        Language.ENGLISH -> "en"
        Language.BANGLA -> "bn"
    }

/** In the language in which the app is shown. */
@Composable
@ReadOnlyComposable
fun FormName.shown(): String = speaker().shown(this)

/** For a line about a record; the phone may not have its form any more. */
@Composable
@ReadOnlyComposable
internal fun FormName?.orRecord(): String = this?.shown() ?: words(R.string.collect_record)
