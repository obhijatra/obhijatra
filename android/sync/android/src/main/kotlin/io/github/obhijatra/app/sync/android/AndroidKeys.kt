// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import io.github.obhijatra.app.core.crypto.SigningKey
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.PhoneKeys
import java.math.BigInteger
import java.security.KeyPairGenerator
import java.security.PrivateKey
import java.security.ProviderException
import java.security.Signature
import java.security.SignatureException
import java.security.interfaces.ECPublicKey
import java.security.spec.ECGenParameterSpec
import java.security.spec.ECPoint
import javax.crypto.KeyGenerator
import javax.crypto.Mac
import javax.crypto.SecretKey

/**
 * Keys in the secure hardware of the phone. None of them asks for a fingerprint or the phone's own PIN:
 * several people may share a phone, and records are also sent when nobody is there.
 */
internal class AndroidKeys(context: Context, private val entries: KeyStoreEntries = KeyStoreEntries("obhijatra.key.")) :
    PhoneKeys {
    /** A chip of its own only for keys. Few phones have one. */
    private val strongBox = context.packageManager.hasSystemFeature(PackageManager.FEATURE_STRONGBOX_KEYSTORE)

    /**
     * Requests are signed in the background as well, so this key also works while the phone's screen is
     * locked.
     */
    override fun createSigningKey(name: String): SigningKey {
        create {
            val spec = spec(name).setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1")).setIsStrongBoxBacked(it)
            KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, ANDROID_KEY_STORE)
                .apply { initialize(spec.build()) }
                .generateKeyPair()
        }
        return signingKey(name) ?: throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE)
    }

    override fun signingKey(name: String): SigningKey? = entries.use { store ->
        if (store.getKey(entries.alias(name), null) !is PrivateKey) return@use null
        val public = store.getCertificate(entries.alias(name))?.publicKey as? ECPublicKey
        public?.let { StoredSigningKey(entries, name, it.w) }
    }

    /**
     * Only Android 15 and newer are asked to hold a key to [onlyUnlocked]: older versions have faults that
     * would lose the key when the person changes how the phone is unlocked.
     */
    override fun createFactor(name: String, onlyUnlocked: Boolean) {
        create {
            val spec = spec(name).setIsStrongBoxBacked(it)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.VANILLA_ICE_CREAM) {
                spec.setUnlockedDeviceRequired(onlyUnlocked)
            }
            KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_HMAC_SHA256, ANDROID_KEY_STORE)
                .apply { init(spec.build()) }
                .generateKey()
        }
    }

    override fun factor(name: String, message: ByteArray): ByteArray? = entries.use { store ->
        val key = store.getKey(entries.alias(name), null) as? SecretKey ?: return@use null
        Mac.getInstance(KeyProperties.KEY_ALGORITHM_HMAC_SHA256).apply { init(key) }.doFinal(message)
    }

    override fun delete(name: String) = entries.delete(name)

    override fun names(): Set<String> = entries.names()

    private fun spec(name: String) = KeyGenParameterSpec.Builder(entries.alias(name), KeyProperties.PURPOSE_SIGN)
        .setDigests(KeyProperties.DIGEST_SHA256)

    private fun create(make: (strongBox: Boolean) -> Unit) {
        if (strongBox) {
            try {
                make(true)
                return
            } catch (_: ProviderException) {
                // The chip is full or busy, or cannot hold this kind of key. The phone has other secure hardware.
            }
        }
        entries.use { make(false) }
    }
}

private class StoredSigningKey(private val entries: KeyStoreEntries, private val name: String, point: ECPoint) :
    SigningKey {
    override val x: ByteArray = point.affineX.toBytes()
    override val y: ByteArray = point.affineY.toBytes()

    override fun sign(message: ByteArray): ByteArray = entries.use { store ->
        val key = store.getKey(entries.alias(name), null) as? PrivateKey ?: return@use null
        val signature = Signature.getInstance("SHA256withECDSA").apply {
            initSign(key)
            update(message)
        }
        rawSignature(signature.sign())
    } ?: throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE)
}

/** The numbers r and s of a P-256 signature that the platform wrote as DER, 32 bytes each. */
internal fun rawSignature(der: ByteArray): ByteArray {
    fun number(at: Int): ByteArray {
        val length = der.getOrNull(at + 1)?.toInt() ?: 0
        if (der.getOrNull(at)?.toInt() != DER_INTEGER || length !in 1..NUMBER + 1 || at + 2 + length > der.size) {
            throw SignatureException("The key store gave something else than a signature")
        }
        return der.copyOfRange(at + 2, at + 2 + length)
    }
    val r = number(2)
    val s = number(4 + r.size)
    return BigInteger(1, r).toBytes() + BigInteger(1, s).toBytes()
}

private const val DER_INTEGER = 2
private const val NUMBER = 32

/** Without the sign byte that Java may put in front, and filled up with zeros. */
private fun BigInteger.toBytes(): ByteArray {
    val bytes = toByteArray().takeLast(NUMBER).toByteArray()
    return ByteArray(NUMBER - bytes.size) + bytes
}
