// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.phone.TestPhone
import java.nio.file.Files
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals

/** A phone with one person on it, whose store is open. */
internal class Place(val test: TestScope, val store: TestStore, val person: String) {
    val phone get() = store.phone
    var vault: Vault = store.vault(person)
        private set

    /** The app is closed and started again. The store is locked then, unless [unlock] says otherwise. */
    suspend fun reopen(unlock: Boolean = true): Vault {
        store.restart()
        vault = store.vault(person)
        if (unlock) vault.unlock(GOOD_PIN)
        return vault
    }

    suspend fun row(): PersonRow = store.registry.person(person)
}

/** Runs a test on a new made-up phone. Its files are gone afterwards. */
internal fun onPhone(
    timeout: Duration = 60.seconds,
    work: CoroutineDispatcher = Dispatchers.Unconfined,
    test: suspend Place.() -> Unit
) = runTest(timeout = timeout) {
    val folder = Files.createTempDirectory("store").toFile()
    try {
        val store = TestStore(TestPhone(folder, testScheduler), work)
        val place = Place(this, store, store.addPerson())
        place.vault.unlock(GOOD_PIN)
        place.test()
    } finally {
        folder.deleteRecursively()
    }
}

/** Says that [work] fails with this code, and returns the error to look at its facts. */
internal suspend fun assertFails(code: DeviceError.Code, work: suspend () -> Any?): DeviceError {
    val result = try {
        work()
    } catch (e: DeviceError) {
        assertEquals(code, e.code)
        return e
    }
    throw AssertionError("$code was expected, not $result")
}
