// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import io.github.obhijatra.app.core.crypto.SigningKey
import io.github.obhijatra.app.core.crypto.randomBytes
import java.util.concurrent.ConcurrentHashMap
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/** A phone's key store in plain memory. It outlives the app, but not the phone. */
class TestKeys : PhoneKeys {
    private val signing = ConcurrentHashMap<String, TestKey>()
    private val factors = ConcurrentHashMap<String, ByteArray>()
    private val onlyUnlocked = ConcurrentHashMap.newKeySet<String>()

    /** The phone itself is locked, as in a pocket. */
    @Volatile
    var phoneLocked = false

    /** Asked before every call with the name of the key; may throw, to play a key store with a fault. */
    @Volatile
    var fault: (name: String) -> Unit = {}

    override fun createSigningKey(name: String): SigningKey {
        fault(name)
        return TestKey.make().also { signing[name] = it }
    }

    override fun signingKey(name: String): SigningKey? {
        fault(name)
        return signing[name]
    }

    override fun createFactor(name: String, onlyUnlocked: Boolean) {
        fault(name)
        factors[name] = randomBytes(FACTOR)
        if (onlyUnlocked) this.onlyUnlocked += name else this.onlyUnlocked -= name
    }

    override fun factor(name: String, message: ByteArray): ByteArray? {
        fault(name)
        val factor = factors[name] ?: return null
        if (phoneLocked && name in onlyUnlocked) throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE)
        return Mac.getInstance(HMAC).run {
            init(SecretKeySpec(factor, HMAC))
            doFinal(message)
        }
    }

    override fun delete(name: String) {
        fault(name)
        signing -= name
        factors -= name
    }

    override fun names(): Set<String> {
        fault("")
        return signing.keys + factors.keys
    }

    /** What the key store holds now, for a second phone that goes on from the same moment. */
    fun copy(): TestKeys = TestKeys().also {
        it.signing += signing
        it.factors += factors
        it.onlyUnlocked += onlyUnlocked
    }

    private companion object {
        const val FACTOR = 32
        const val HMAC = "HmacSHA256"
    }
}
