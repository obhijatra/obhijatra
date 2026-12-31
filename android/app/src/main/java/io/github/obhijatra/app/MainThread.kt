// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.os.StrictMode

/**
 * In test builds Android notes in its log where the main thread waits for the disk or the network, with the place in
 * the code and nothing of what is read. The tests on an emulator count that as a fault.
 */
internal fun watchTheMainThread() {
    if (!BuildConfig.DEBUG) return
    val policy = StrictMode.ThreadPolicy.Builder().detectDiskReads().detectDiskWrites().detectNetwork().penaltyLog()
    StrictMode.setThreadPolicy(policy.build())
}

/** For the two small files without which the first picture would have the wrong language or colours. */
internal fun <T> readBeforeTheFirstPicture(read: () -> T): T {
    val policy = StrictMode.allowThreadDiskReads()
    return try {
        read()
    } finally {
        StrictMode.setThreadPolicy(policy)
    }
}
