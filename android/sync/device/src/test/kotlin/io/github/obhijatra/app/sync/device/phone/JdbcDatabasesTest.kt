// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import org.junit.Rule
import org.junit.rules.TemporaryFolder

/** The PC's database must do what the phone's does, or the tests that stand on it prove nothing. */
class JdbcDatabasesTest : DatabaseContract() {
    @get:Rule
    val folder = TemporaryFolder()

    override fun databases(): Databases = JdbcDatabases(folder.root)
}
