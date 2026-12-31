// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.app.Application
import android.os.SystemClock
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.io.IOException
import kotlin.math.abs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowStatFs

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class AndroidPhoneTest {
    private val context = ApplicationProvider.getApplicationContext<Application>()

    private object NoHttp : Http {
        override suspend fun send(request: HttpRequest): HttpAnswer = throw IOException("no network in this test")
    }

    @Test
    fun thePhoneAnswers() {
        ShadowStatFs.registerStats(context.noBackupFilesDir, 1000, 60, 50)
        val phone = AndroidPhone(context, NoHttp)
        assertSame(NoHttp, phone.http)
        assertEquals(50L * ShadowStatFs.BLOCK_SIZE, phone.freeSpace())
        assertEquals(SystemClock.elapsedRealtime(), phone.elapsed())
        assertTrue(abs(System.currentTimeMillis() - phone.now()) < 60_000)
        assertTrue(phone.random() in 0.0..1.0)
        assertEquals(emptySet<String>(), phone.databases.names())
    }
}
