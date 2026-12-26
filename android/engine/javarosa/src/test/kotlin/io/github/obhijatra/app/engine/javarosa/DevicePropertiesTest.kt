// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.FormSource
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.api.UserDetails
import kotlinx.coroutines.runBlocking
import org.javarosa.core.services.PropertyManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A form that asks for device details opens, and gets only what the app hands in. Its only question is
 * shown only when the deviceid and phonenumber preloads and a property('deviceid') calculation are all
 * empty, so reaching it proves they are. Without NoDeviceProperties, JavaRosa fails to work out property():
 * its default property manager needs a storage factory.
 */
class DevicePropertiesTest {
    private suspend fun open(options: SessionOptions): FormSession =
        JavaRosaFormEngine().load(FormSource(TestForms.deviceDetails.toByteArray())).open(options)

    @Test
    fun formAskingForDeviceDetailsOpensWithThemEmpty() = runBlocking<Unit> {
        open(SessionOptions()).use { session ->
            assertSame(NoDeviceProperties, PropertyManager.`__`())
            assertEquals("/data/name", session.screen().page?.ref?.path)
            assertEquals(listOf("/data/name"), session.pages().map { it.path })
        }
    }

    @Test
    fun theFormGetsWhatTheAppHandsInAndNothingElse() = runBlocking<Unit> {
        val options = SessionOptions(device = "invented-device", user = UserDetails(phone = "0000"))
        open(options).use { session ->
            val xml = session.save().xml
            assertTrue(
                xml,
                "<deviceid>invented-device</deviceid><phonenumber>0000</phonenumber><copied></copied>" in xml
            )
            assertEquals(emptyList<String>(), session.pages().map { it.path })
        }
    }
}
