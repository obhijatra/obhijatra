// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.SigningKey
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.phone.Database
import io.github.obhijatra.app.sync.device.phone.Databases
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.PhoneKeys
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.Writer

/** The same phone, but the faults of its databases and its key store come out as [DeviceError]. */
internal class PhoneWithErrors(phone: Phone) : Phone by phone {
    override val databases: Databases = DatabasesWithErrors(phone.databases)
    override val keys: PhoneKeys = KeysWithErrors(phone.keys)
}

private class DatabasesWithErrors(private val databases: Databases) : Databases {
    override fun open(name: String): Database = DatabaseWithErrors(orError { databases.open(name) })

    override fun delete(name: String) = orError { databases.delete(name) }

    override fun names(): Set<String> = orError { databases.names() }
}

private class DatabaseWithErrors(private val database: Database) : Database {
    override suspend fun <T> read(work: (Reader) -> T): T = orError { database.read(work) }

    override suspend fun <T> write(work: (Writer) -> T): T = orError { database.write(work) }

    override suspend fun close() = orError { database.close() }
}

private class KeysWithErrors(private val keys: PhoneKeys) : PhoneKeys {
    override fun createSigningKey(name: String): SigningKey = SignerWithErrors(orError { keys.createSigningKey(name) })

    override fun signingKey(name: String): SigningKey? = orError { keys.signingKey(name) }?.let(::SignerWithErrors)

    override fun createFactor(name: String, onlyUnlocked: Boolean) = orError { keys.createFactor(name, onlyUnlocked) }

    override fun factor(name: String, message: ByteArray): ByteArray? = orError { keys.factor(name, message) }

    override fun delete(name: String) = orError { keys.delete(name) }

    override fun names(): Set<String> = orError { keys.names() }
}

private class SignerWithErrors(private val key: SigningKey) : SigningKey by key {
    override fun sign(message: ByteArray): ByteArray = orError { key.sign(message) }
}

private inline fun <T> orError(work: () -> T): T = try {
    work()
} catch (e: PhoneFault) {
    val code = when (e.code) {
        PhoneFault.Code.STORAGE_FULL -> DeviceError.Code.STORAGE_FULL
        PhoneFault.Code.STORAGE_UNAVAILABLE -> DeviceError.Code.STORAGE_UNAVAILABLE
        PhoneFault.Code.KEYS_UNAVAILABLE -> DeviceError.Code.KEYS_UNAVAILABLE
    }
    throw DeviceError(code, cause = e)
}
