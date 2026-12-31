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
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

/** Whatever part of the phone fails, whoever asked hears it as an error that has wording for people. */
class PhoneWithErrorsTest {
    /** A phone on which every call fails once [now] says how. */
    private class Broken(phone: Phone) : Phone by phone {
        var now: PhoneFault? = null

        private fun <T> orFail(work: () -> T): T = now?.let { throw it } ?: work()

        private val good = phone.databases
        override val databases = object : Databases {
            override fun open(name: String): Database = orFail { Failing(good.open(name)) }

            override fun delete(name: String) = orFail { good.delete(name) }

            override fun names() = orFail { good.names() }
        }

        private inner class Failing(private val database: Database) : Database {
            override suspend fun <T> read(work: (Reader) -> T): T = now?.let { throw it } ?: database.read(work)

            override suspend fun <T> write(work: (Writer) -> T): T = now?.let { throw it } ?: database.write(work)

            override suspend fun close() = now?.let { throw it } ?: database.close()
        }

        private val real = phone.keys
        override val keys = object : PhoneKeys {
            override fun createSigningKey(name: String) = orFail { signer(real.createSigningKey(name)) }

            override fun signingKey(name: String) = orFail { real.signingKey(name)?.let(::signer) }

            override fun createFactor(name: String, onlyUnlocked: Boolean) =
                orFail { real.createFactor(name, onlyUnlocked) }

            override fun factor(name: String, message: ByteArray) = orFail { real.factor(name, message) }

            override fun delete(name: String) = orFail { real.delete(name) }

            override fun names() = orFail { real.names() }
        }

        private fun signer(key: SigningKey) = object : SigningKey by key {
            override fun sign(message: ByteArray) = orFail { key.sign(message) }
        }
    }

    @Test
    fun `every fault of the phone becomes an error of this app`() = onPhone {
        val broken = Broken(phone)
        val seen = PhoneWithErrors(broken)
        val database = seen.databases.open("some")
        seen.keys.createFactor("factor")
        val made = seen.keys.createSigningKey("signer")
        val found = checkNotNull(seen.keys.signingKey("signer"))
        assertEquals(made.x.toList(), found.x.toList())
        assertEquals(64, found.sign(ByteArray(1)).size)
        database.write { it.execute("CREATE TABLE t (n)") }
        val calls = listOf<suspend () -> Any?>(
            { seen.databases.open("some") },
            { seen.databases.names() },
            { seen.databases.delete("some") },
            { database.read { it.query("SELECT n FROM t") {} } },
            { database.write { it.execute("DELETE FROM t") } },
            { database.close() },
            { seen.keys.createSigningKey("a") },
            { seen.keys.signingKey("signer") },
            { made.sign(ByteArray(1)) },
            { found.sign(ByteArray(1)) },
            { seen.keys.createFactor("a") },
            { seen.keys.factor("factor", ByteArray(1)) },
            { seen.keys.delete("a") },
            { seen.keys.names() }
        )
        for (code in PhoneFault.Code.entries) {
            val fault = PhoneFault(code)
            broken.now = fault
            for (call in calls) assertSame(fault, assertFails(DeviceError.Code.valueOf(code.name), call).cause)
        }
    }
}
