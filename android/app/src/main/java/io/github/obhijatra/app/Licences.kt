// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Context
import java.io.Reader

/**
 * The texts of the licences screen, in their order: the libraries inside this app with what they bring along, then
 * the notices of the whole product. The build writes both into the app. Whoever reads them closes them.
 */
internal fun Context.licences(): List<Reader> =
    listOf("third-party-libraries.txt", "third-party-notices.txt").map { assets.open(it).bufferedReader() }
