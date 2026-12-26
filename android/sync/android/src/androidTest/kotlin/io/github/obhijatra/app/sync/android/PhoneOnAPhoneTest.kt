// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/** The parts put together as in the app. */
@RunWith(AndroidJUnit4::class)
class PhoneOnAPhoneTest {
    private object NoHttp : Http {
        override suspend fun send(request: HttpRequest): HttpAnswer = throw IOException("no network in this test")
    }

    @Test
    fun aPhoneKeepsDataAndKeys() = runBlocking<Unit> {
        val phone = AndroidPhone(ApplicationProvider.getApplicationContext<Context>(), NoHttp)
        assertTrue(phone.freeSpace() > 0)
        assertEquals(phone.network.facts.value.offline, phone.network.facts.value.id == "")
        phone.keys.createFactor(NAME)
        phone.databases.open(NAME).write { it.execute("CREATE TABLE t (n INTEGER)") }
        assertTrue(NAME in phone.keys.names() && NAME in phone.databases.names())
        phone.keys.delete(NAME)
        phone.databases.delete(NAME)
        assertTrue(NAME !in phone.keys.names() && NAME !in phone.databases.names())
    }

    private companion object {
        const val NAME = "test-phone"
    }
}
