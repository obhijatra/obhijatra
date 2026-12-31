// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.security.keystore.KeyPermanentlyInvalidatedException
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.io.IOException
import java.security.GeneralSecurityException
import java.security.KeyStore
import java.security.ProviderException

internal const val ANDROID_KEY_STORE = "AndroidKeyStore"

/** The app's entries in Android's key store that are of one kind: their names there start with [prefix]. */
internal class KeyStoreEntries(private val prefix: String, private val sleep: (Long) -> Unit = Thread::sleep) {
    fun alias(name: String): String = prefix + name

    /**
     * Runs [work] with the key store; null means that there is no such key, or that Android has made it
     * unusable for good. The key store is a separate program that on many phones fails now and then under
     * load and works again a moment later, so every other failure is tried again before it is reported.
     */
    fun <T : Any> use(work: (KeyStore) -> T?): T? {
        lateinit var fault: Exception
        for (wait in waits) {
            sleep(wait)
            try {
                return work(KeyStore.getInstance(ANDROID_KEY_STORE).apply { load(null) })
            } catch (_: KeyPermanentlyInvalidatedException) {
                return null
            } catch (e: GeneralSecurityException) {
                fault = e
            } catch (e: ProviderException) {
                fault = e
            } catch (e: IOException) {
                fault = e
            }
        }
        throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE, fault)
    }

    fun delete(name: String) {
        use { if (it.containsAlias(alias(name))) it.deleteEntry(alias(name)) }
    }

    fun names(): Set<String> = use { store ->
        store.aliases().toList().filter { it.startsWith(prefix) }.map { it.removePrefix(prefix) }.toSet()
    }.orEmpty()

    private companion object {
        val waits = listOf(0L, 50L, 200L, 800L)
    }
}
