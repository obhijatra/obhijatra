// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.app.usage.StorageStatsManager
import android.content.Context
import android.os.Process

/**
 * How many bytes the app keeps on this phone, itself not counted. Android counts them for each app, so nothing has to
 * be looked through; still not for the main thread.
 */
internal fun Context.keptBytes(): Long = getSystemService(StorageStatsManager::class.java)
    .queryStatsForPackage(applicationInfo.storageUuid, packageName, Process.myUserHandle())
    .dataBytes
