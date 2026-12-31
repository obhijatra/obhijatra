// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.database.sqlite.SQLiteAccessPermException
import android.database.sqlite.SQLiteCantOpenDatabaseException
import android.database.sqlite.SQLiteDatabaseCorruptException
import android.database.sqlite.SQLiteDatabaseLockedException
import android.database.sqlite.SQLiteDiskIOException
import android.database.sqlite.SQLiteException
import android.database.sqlite.SQLiteFullException
import android.database.sqlite.SQLiteOutOfMemoryException
import android.database.sqlite.SQLiteReadOnlyDatabaseException
import android.database.sqlite.SQLiteTableLockedException
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.PhoneFault.Code
import java.io.IOException
import net.zetetic.database.sqlcipher.SQLiteNotADatabaseException

/** Tells faults of the phone's storage from mistakes in the SQL, which are thrown on as they are. */
internal class Faults(private val freeSpace: () -> Long) {
    fun of(e: SQLiteException): Exception = when (e) {
        is SQLiteFullException -> PhoneFault(Code.STORAGE_FULL, e)

        is SQLiteDiskIOException, is SQLiteCantOpenDatabaseException -> ofFile(e)

        // SQLCipher says "not a database" when the key does not fit.
        is SQLiteDatabaseCorruptException, is SQLiteNotADatabaseException, is SQLiteReadOnlyDatabaseException,
        is SQLiteAccessPermException, is SQLiteDatabaseLockedException, is SQLiteTableLockedException,
        is SQLiteOutOfMemoryException -> PhoneFault(Code.STORAGE_UNAVAILABLE, e)

        else -> e
    }

    fun of(e: IOException): PhoneFault = ofFile(e)

    /** SQLite and Java report a full phone in several ways, for example as a file that cannot be made. */
    private fun ofFile(e: Exception) =
        PhoneFault(if (freeSpace() < NOTHING_LEFT) Code.STORAGE_FULL else Code.STORAGE_UNAVAILABLE, e)

    private companion object {
        const val NOTHING_LEFT = 1024 * 1024
    }
}
