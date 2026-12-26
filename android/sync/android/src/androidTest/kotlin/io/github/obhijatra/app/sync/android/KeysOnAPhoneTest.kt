// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import java.security.KeyStore
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class KeysOnAPhoneTest : KeysContract() {
    private val store = KeyStore.getInstance(ANDROID_KEY_STORE).apply { load(null) }

    private fun aliases() = store.aliases().toList().filter { it.startsWith("test.") }

    @After
    fun tearDown() = aliases().forEach(store::deleteEntry)

    @Test
    fun noKeyCanBeTakenOut() {
        keys().createSigningKey("a")
        keys().createFactor("b")
        KeyStoreWrap(KeyStoreEntries(WRAPS)).wrap("c", ByteArray(32))
        assertEquals(setOf(OURS + "a", OURS + "b", WRAPS + "c"), aliases().toSet())
        for (alias in aliases()) assertNull(store.getKey(alias, null).encoded)
    }
}
