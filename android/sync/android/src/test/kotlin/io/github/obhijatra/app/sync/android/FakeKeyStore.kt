// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.security.keystore.KeyGenParameterSpec
import java.io.InputStream
import java.io.OutputStream
import java.security.Key
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.KeyPairGeneratorSpi
import java.security.KeyStoreSpi
import java.security.Provider
import java.security.PublicKey
import java.security.SecureRandom
import java.security.Security
import java.security.cert.Certificate
import java.security.spec.AlgorithmParameterSpec
import java.util.Collections
import java.util.Date
import java.util.Enumeration
import javax.crypto.KeyGeneratorSpi
import javax.crypto.SecretKey
import javax.crypto.spec.SecretKeySpec
import org.junit.rules.ExternalResource

/**
 * Stands in for Android's key store, which a PC does not have: ordinary keys in memory. [before] is called
 * with "load" or "generate" before each of these and may throw.
 */
class FakeKeyStore : ExternalResource() {
    var before: (what: String, spec: KeyGenParameterSpec?) -> Unit = { _, _ -> }
    val keys = mutableMapOf<String, Pair<Key, PublicKey?>>()
    val specs = mutableMapOf<String, KeyGenParameterSpec>()

    override fun before() {
        Security.addProvider(FakeProvider())
    }

    override fun after() = Security.removeProvider(ANDROID_KEY_STORE)

    private fun add(spec: KeyGenParameterSpec, private: Key, public: PublicKey?) {
        specs[spec.keystoreAlias] = spec
        keys[spec.keystoreAlias] = private to public
    }

    private inner class FakeProvider : Provider(ANDROID_KEY_STORE, 1.0, "for tests") {
        init {
            putService(Maker(this, "KeyStore", ANDROID_KEY_STORE) { Store() })
            putService(Maker(this, "KeyPairGenerator", "EC") { Pairs() })
            putService(Maker(this, "KeyGenerator", "AES") { Secrets("AES") })
            putService(Maker(this, "KeyGenerator", "HmacSHA256") { Secrets("HmacSHA256") })
        }
    }

    private class Maker(provider: Provider, type: String, algorithm: String, private val make: () -> Any) :
        Provider.Service(provider, type, algorithm, "", null, null) {
        override fun newInstance(parameter: Any?): Any = make()
    }

    private inner class Pairs : KeyPairGeneratorSpi() {
        private lateinit var spec: KeyGenParameterSpec

        override fun initialize(size: Int, random: SecureRandom?) = throw UnsupportedOperationException()

        override fun initialize(params: AlgorithmParameterSpec, random: SecureRandom?) {
            spec = params as KeyGenParameterSpec
        }

        override fun generateKeyPair(): KeyPair {
            before("generate", spec)
            val generator = KeyPairGenerator.getInstance("EC").apply { initialize(spec.algorithmParameterSpec) }
            return generator.generateKeyPair().also { add(spec, it.private, it.public) }
        }
    }

    private inner class Secrets(private val algorithm: String) : KeyGeneratorSpi() {
        private lateinit var spec: KeyGenParameterSpec

        override fun engineInit(random: SecureRandom?) = throw UnsupportedOperationException()

        override fun engineInit(size: Int, random: SecureRandom?) = throw UnsupportedOperationException()

        override fun engineInit(params: AlgorithmParameterSpec, random: SecureRandom?) {
            spec = params as KeyGenParameterSpec
        }

        override fun engineGenerateKey(): SecretKey {
            before("generate", spec)
            return SecretKeySpec(SecureRandom().generateSeed(32), algorithm).also { add(spec, it, null) }
        }
    }

    private inner class Store : KeyStoreSpi() {
        override fun engineLoad(stream: InputStream?, password: CharArray?) = before("load", null)

        override fun engineGetKey(alias: String, password: CharArray?): Key? = keys[alias]?.first

        override fun engineGetCertificate(alias: String): Certificate? = keys[alias]?.second?.let(::BareCertificate)

        override fun engineDeleteEntry(alias: String) {
            keys.remove(alias)
        }

        override fun engineAliases(): Enumeration<String> = Collections.enumeration(keys.keys.toList())

        override fun engineContainsAlias(alias: String): Boolean = alias in keys

        override fun engineSize(): Int = keys.size

        override fun engineIsKeyEntry(alias: String): Boolean = alias in keys

        override fun engineIsCertificateEntry(alias: String): Boolean = false

        override fun engineGetCertificateChain(alias: String): Array<Certificate>? = null

        override fun engineGetCertificateAlias(certificate: Certificate): String? = null

        override fun engineGetCreationDate(alias: String): Date? = null

        override fun engineStore(stream: OutputStream?, password: CharArray?) = Unit

        override fun engineSetKeyEntry(a: String, k: Key, p: CharArray?, c: Array<out Certificate>?) =
            throw UnsupportedOperationException()

        override fun engineSetKeyEntry(a: String, k: ByteArray, c: Array<out Certificate>?) =
            throw UnsupportedOperationException()

        override fun engineSetCertificateEntry(a: String, c: Certificate) = throw UnsupportedOperationException()
    }

    private class BareCertificate(private val key: PublicKey) : Certificate("none") {
        override fun getPublicKey(): PublicKey = key

        override fun getEncoded(): ByteArray = key.encoded

        override fun verify(key: PublicKey) = Unit

        override fun verify(key: PublicKey, provider: String) = Unit

        override fun toString(): String = "a public key"
    }
}
