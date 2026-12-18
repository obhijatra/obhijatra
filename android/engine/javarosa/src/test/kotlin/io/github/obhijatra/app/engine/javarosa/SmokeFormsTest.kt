// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

/** The fingerprint check itself, with seeded wrong files (no download needed). */
class SmokeFormsTest {
    @Test
    fun gitBlobSha1MatchesGitItself() {
        // Values printed by `git hash-object` for an empty file and for "hello" plus a line break.
        assertEquals("e69de29bb2d1d6434b8b29ae775ad8c2e48c5391", SmokeForms.gitBlobSha1(ByteArray(0)))
        assertEquals("ce013625030ba8dba906f756967f9e9ca394464a", SmokeForms.gitBlobSha1("hello\n".toByteArray()))
    }

    @Test
    fun trapWrongSizeIsRefused() {
        assertNotNull(SmokeForms.problem(SmokeForm.CHILD_VACCINATION, ByteArray(10)))
    }

    @Test
    fun trapRightSizeWrongContentIsRefused() {
        val problem = SmokeForms.problem(SmokeForm.CHILD_VACCINATION, ByteArray(SmokeForm.CHILD_VACCINATION.size))
        assertNotNull(problem)
        assertEquals(true, problem!!.startsWith("git blob SHA-1"))
    }

    @Test
    fun theRealFileIsAcceptedAndOneChangedByteIsRefused() {
        val bytes = SmokeForms.load(SmokeForm.CHILD_VACCINATION)
        assertNull(SmokeForms.problem(SmokeForm.CHILD_VACCINATION, bytes))
        val changed = bytes.copyOf()
        changed[changed.size / 2] = (changed[changed.size / 2] + 1).toByte()
        assertNotNull(SmokeForms.problem(SmokeForm.CHILD_VACCINATION, changed))
    }
}
