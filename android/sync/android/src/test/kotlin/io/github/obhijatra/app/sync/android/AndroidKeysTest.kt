// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.content.pm.PackageManager.FEATURE_STRONGBOX_KEYSTORE
import android.os.Build
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.security.keystore.StrongBoxUnavailableException
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.security.KeyStoreException
import java.security.ProviderException
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.util.ReflectionHelpers

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class AndroidKeysTest : KeysContract() {
    @get:Rule
    val store = FakeKeyStore()

    private val waits = mutableListOf<Long>()

    override fun keys(prefix: String) = AndroidKeys(context, KeyStoreEntries(prefix) { if (it > 0) waits += it })

    @Test
    fun keysAskForNobodyAndOnlyThePinNeedsAnUnlockedPhone() {
        keys().createSigningKey("sign")
        keys().createFactor("pin")
        keys().createFactor("names", onlyUnlocked = false)
        for (spec in store.specs.values) {
            assertFalse(spec.isUserAuthenticationRequired)
            assertFalse(spec.isStrongBoxBacked)
            assertEquals(KeyProperties.PURPOSE_SIGN, spec.purposes)
            assertArrayEquals(arrayOf(KeyProperties.DIGEST_SHA256), spec.digests)
        }
        assertFalse(store.specs.getValue(OURS + "sign").isUnlockedDeviceRequired)
        assertTrue(store.specs.getValue(OURS + "pin").isUnlockedDeviceRequired)
        assertFalse(store.specs.getValue(OURS + "names").isUnlockedDeviceRequired)
    }

    @Test
    fun beforeAndroid15NoKeyDependsOnHowThePhoneIsUnlocked() {
        ReflectionHelpers.setStaticField(Build.VERSION::class.java, "SDK_INT", 34)
        keys().createFactor("pin")
        assertFalse(store.specs.getValue(OURS + "pin").isUnlockedDeviceRequired)
    }

    @Test
    fun theKeyChipIsUsedWhereThereIsOneAndItWorks() {
        shadowOf(context.packageManager).setSystemFeature(FEATURE_STRONGBOX_KEYSTORE, true)
        keys().createSigningKey("a")
        keys().createFactor("b")
        assertTrue(store.specs.values.all { it.isStrongBoxBacked })
        store.before = { _, spec -> if (spec?.isStrongBoxBacked == true) throw StrongBoxUnavailableException() }
        assertNotNull(keys().createSigningKey("a"))
        keys().createFactor("b")
        assertTrue(store.specs.values.none { it.isStrongBoxBacked })
    }

    @Test
    fun aFaultThatPassesIsWaitedOut() {
        val key = keys().createSigningKey("a")
        var faults = 0
        store.before = { _, _ ->
            faults++
            if (faults == 1) throw KeyStoreException("made up")
            if (faults == 2) throw ProviderException("Keystore operation failed")
        }
        assertEquals(64, key.sign(ByteArray(1)).size)
        assertEquals(listOf(50L, 200L), waits)
    }

    @Test
    fun aFaultThatStaysIsReported() {
        val keys = keys()
        val key = keys.createSigningKey("a")
        store.before = { _, _ -> throw ProviderException("Keystore operation failed") }
        assertUnavailable { key.sign(ByteArray(1)) }
        assertEquals(listOf(50L, 200L, 800L), waits)
        assertUnavailable { keys.signingKey("a") }
        assertUnavailable { keys.factor("a", ByteArray(1)) }
        assertUnavailable { keys.createFactor("b") }
        assertUnavailable { keys.createSigningKey("b") }
        assertUnavailable { keys.names() }
    }

    @Test
    fun aKeyThatAndroidHasGivenUpCountsAsMissing() {
        val keys = keys()
        keys.createSigningKey("a")
        keys.createFactor("b")
        store.before = { _, _ -> throw KeyPermanentlyInvalidatedException() }
        assertNull(keys.signingKey("a"))
        assertNull(keys.factor("b", ByteArray(1)))
        assertEquals(emptyList<Long>(), waits)
    }

    private fun assertUnavailable(work: () -> Unit) {
        val fault = assertThrows(PhoneFault::class.java) { work() }
        assertEquals(PhoneFault.Code.KEYS_UNAVAILABLE, fault.code)
    }
}
