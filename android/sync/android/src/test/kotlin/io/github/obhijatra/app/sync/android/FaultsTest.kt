// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.database.sqlite.SQLiteCantOpenDatabaseException
import android.database.sqlite.SQLiteConstraintException
import android.database.sqlite.SQLiteDatabaseCorruptException
import android.database.sqlite.SQLiteDiskIOException
import android.database.sqlite.SQLiteException
import android.database.sqlite.SQLiteFullException
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.PhoneFault.Code
import java.io.IOException
import net.zetetic.database.sqlcipher.SQLiteNotADatabaseException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class FaultsTest {
    private val roomy = Faults { 1L shl 30 }
    private val full = Faults { 4096 }

    private fun code(e: Exception, cause: Exception): Code {
        assertSame(cause, e.cause)
        return (e as PhoneFault).code
    }

    @Test
    fun aFullPhoneIsToldFromADamagedOne() {
        val always = SQLiteFullException()
        assertEquals(Code.STORAGE_FULL, code(roomy.of(always), always))
        for (e in listOf(SQLiteDiskIOException(), SQLiteCantOpenDatabaseException())) {
            assertEquals(Code.STORAGE_FULL, code(full.of(e), e))
            assertEquals(Code.STORAGE_UNAVAILABLE, code(roomy.of(e), e))
        }
        val file = IOException()
        assertEquals(Code.STORAGE_FULL, code(full.of(file), file))
        assertEquals(Code.STORAGE_UNAVAILABLE, code(roomy.of(file), file))
        for (e in listOf(SQLiteDatabaseCorruptException(), SQLiteNotADatabaseException())) {
            assertEquals(Code.STORAGE_UNAVAILABLE, code(full.of(e), e))
        }
    }

    @Test
    fun aMistakeInTheSqlStaysWhatItIs() {
        for (e in listOf(SQLiteConstraintException(), SQLiteException("no such table"))) assertSame(e, roomy.of(e))
    }
}
