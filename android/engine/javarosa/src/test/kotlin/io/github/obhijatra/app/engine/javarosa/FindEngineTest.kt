// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormEngine
import org.junit.Assert.assertEquals
import org.junit.Test

/** The app knows the facade only, and has to come from there to the engine that is built into it. */
class FindEngineTest {
    @Test
    fun theFacadeFindsThisEngine() {
        assertEquals(JavaRosaFormEngine::class.java, FormEngine.find().javaClass)
    }
}
