// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.content.Context
import android.content.res.Configuration
import android.os.LocaleList
import androidx.test.core.app.ApplicationProvider
import java.util.Locale

/** The application's context as it is when the app shows this language. */
internal fun contextIn(tag: String): Context {
    val configuration = Configuration().apply { setLocales(LocaleList(Locale.forLanguageTag(tag))) }
    return ApplicationProvider.getApplicationContext<Context>().createConfigurationContext(configuration)
}
