// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.vault.BAD_PIN
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.assertFails
import org.junit.Assert.assertEquals
import org.junit.Test

/** What the lock screen hears of people before anybody has typed a PIN. */
class PeopleListTest {
    private fun Field.shown() = device.people.value.single()

    @Test
    fun `after wrong PINs it is known how many are left, also when the app is opened again`() = atWork {
        assertEquals(null, shown().triesLeft)
        val left = List(10) {
            assertFails(if (it < 9) Code.WRONG_PIN else Code.PIN_LOCKED) { vault.unlock(BAD_PIN) }
            pass(60 * MINUTES)
            val now = shown().triesLeft
            reopen(unlock = false)
            assertEquals(now to 0L, shown().run { triesLeft to waitMs })
            now
        }
        assertEquals((9 downTo 1) + null, left)
        assertEquals(true, shown().pinLocked)
    }

    @Test
    fun `the right PIN makes them count from the beginning`() = atWork {
        assertFails(Code.WRONG_PIN) { vault.unlock(BAD_PIN) }
        quiet()
        assertEquals(9, shown().triesLeft)
        vault.unlock(GOOD_PIN)
        quiet()
        assertEquals(null, shown().triesLeft)
    }

    @Test
    fun `a name that is damaged is told apart from one that comes later`() = atWork {
        fun names() = shown().run { name to nameDamaged }

        suspend fun namesNow(change: (PersonRow) -> PersonRow = { it }): Pair<String, Boolean> {
            vault.registry.change(person, change)
            device.shown()
            quiet()
            return names()
        }
        val whole = row().names
        assertEquals("" to true, namesNow { it.copy(names = whole.copyOf(whole.size - 1)) })
        assertEquals("Test Collector" to false, namesNow { it.copy(names = whole) })

        // Behind a locked screen the phone gives out no key.
        val who = person
        close()
        wake()
        phone.keys.fault = { throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE) }
        start(who, unlock = false)
        assertEquals("" to false, names())
        phone.keys.fault = {}
        assertEquals("Test Collector" to false, namesNow())
    }
}
