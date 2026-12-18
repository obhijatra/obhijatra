// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Position
import io.github.obhijatra.app.engine.api.QuestionKind
import io.github.obhijatra.app.engine.api.QuestionState
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * A form that asks for device details opens and can be walked (no download needed). Without
 * NoDeviceProperties, JavaRosa fails to open it: its default property manager needs a storage factory.
 */
class DevicePropertiesTest {
    @Test
    fun formAskingForDeviceDetailsOpensWithThemEmpty() = runBlocking<Unit> {
        JavaRosaFormEngine().open(TestForms.deviceDetails.toByteArray()).use { session ->
            assertEquals(Position.BeginningOfForm, session.current())
            val name = QuestionState("/data/name", QuestionKind.INPUT, false, false, emptyList())
            assertEquals(Position.Question(name), session.next())
            assertEquals(Position.EndOfForm, session.next())
        }
    }
}
