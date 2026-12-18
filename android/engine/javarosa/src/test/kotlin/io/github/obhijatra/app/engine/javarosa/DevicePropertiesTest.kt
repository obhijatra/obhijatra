// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Position
import io.github.obhijatra.app.engine.api.QuestionKind
import io.github.obhijatra.app.engine.api.QuestionState
import kotlinx.coroutines.runBlocking
import org.javarosa.core.services.PropertyManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

/**
 * A form that asks for device details opens, and gets none (no download needed). Its only question is
 * shown only when the deviceid and phonenumber preloads and a property('deviceid') calculation are all
 * empty, so reaching it proves they are. Without NoDeviceProperties, JavaRosa fails to open the form:
 * its default property manager needs a storage factory.
 */
class DevicePropertiesTest {
    @Test
    fun formAskingForDeviceDetailsOpensWithThemEmpty() = runBlocking<Unit> {
        JavaRosaFormEngine().open(TestForms.deviceDetails.toByteArray()).use { session ->
            assertSame(NoDeviceProperties, PropertyManager.`__`())
            assertEquals(Position.BeginningOfForm, session.current())
            val name = QuestionState("/data/name", QuestionKind.INPUT, false, false, emptyList())
            assertEquals(Position.Question(name), session.next())
            assertEquals(Position.EndOfForm, session.next())
        }
    }
}
