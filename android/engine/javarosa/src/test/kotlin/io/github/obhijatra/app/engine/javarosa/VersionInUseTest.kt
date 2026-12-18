// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.FormDef
import org.junit.Assert.assertTrue
import org.junit.Test

/** The JavaRosa jar these tests run on is the version CI asked for (-Pobhijatra.javarosa). */
class VersionInUseTest {
    @Test
    fun theRequestedJavaRosaJarIsInUse() {
        val expected = Evidence.javaRosaVersion
        val jar = FormDef::class.java.protectionDomain.codeSource.location.path
        assertTrue("JavaRosa came from $jar; expected javarosa-$expected.jar", jar.endsWith("/javarosa-$expected.jar"))
    }
}
