// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.content.Context
import android.os.StatFs
import android.os.SystemClock
import io.github.obhijatra.app.sync.device.phone.Databases
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.Network
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.phone.PhoneKeys
import java.io.File
import kotlin.random.Random

/** The real phone. One object for the whole app, made once: its databases must not be open twice. */
class AndroidPhone(context: Context, override val http: Http) : Phone {
    // Never part of a backup: the keys stay behind in this phone, so a copy could not be opened elsewhere.
    private val files = context.noBackupFilesDir

    override val databases: Databases = SqlCipherDatabases(File(files, "databases"), KeyStoreWrap(), ::freeSpace)
    override val keys: PhoneKeys = AndroidKeys(context)
    override val network: Network = AndroidNetwork(context)

    override fun now(): Long = System.currentTimeMillis()

    override fun elapsed(): Long = SystemClock.elapsedRealtime()

    override fun random(): Double = Random.nextDouble()

    /**
     * What is free right now. Android could clear other apps' caches to make more room, but working out how
     * much takes seconds on some phones, and this is asked before every file.
     */
    override fun freeSpace(): Long = StatFs(files.path).availableBytes
}
