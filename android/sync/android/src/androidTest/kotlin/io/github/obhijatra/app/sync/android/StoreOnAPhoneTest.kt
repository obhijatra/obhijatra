// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.content.Context
import android.util.Log
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.AboutDevice
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceOptions
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.sync.ArrivingAnswer
import io.github.obhijatra.app.sync.device.sync.MadeUpServer
import io.github.obhijatra.app.sync.device.sync.readLink
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.BAD_PIN
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.NewDraft
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.madeUp
import io.github.obhijatra.app.sync.device.vault.madeUpStream
import java.io.File
import java.io.OutputStream
import java.security.DigestInputStream
import java.security.MessageDigest
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith

/** A person's whole store on the real database and the real key store. Only the server is made up. */
@RunWith(AndroidJUnit4::class)
class StoreOnAPhoneTest {
    private val context = ApplicationProvider.getApplicationContext<Context>()
    private val server = MadeUpServer(System::currentTimeMillis)
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val phone = AndroidPhone(
        context,
        object : Http {
            // The server handles one request at a time.
            override suspend fun send(request: HttpRequest): HttpAnswer =
                ArrivingAnswer(synchronized(server) { server.handle(request) })
        }
    )
    private var device = newDevice()

    private fun newDevice() = Device(phone, scope, DeviceOptions("0.1.0", AboutDevice("Android", "Test"), { "en" }))

    @Before
    @After
    fun forgetEverybody() = runBlocking<Unit> {
        device.stop()
        phone.databases.names().forEach(phone.databases::delete)
        phone.keys.names().forEach(phone.keys::delete)
        device = newDevice()
    }

    @After
    fun end() = scope.cancel()

    private suspend fun join(): SyncEngine {
        device.start()
        server.addForm("form-1")
        val enrolment = device.enrol(readLink(server.link(server.newCode())))
        val engine = device.createVault(enrolment.id, GOOD_PIN)
        engine.sendNow()
        return engine
    }

    private suspend fun SyncEngine.draft(name: String): String {
        val version = checkNotNull(vault.library.form("form-1")?.ready)
        val answers = Answers("<data><name>$name</name></data>", name, null)
        return vault.records.create(NewDraft("form-1", version, "uuid:${uuid()}", answers))
    }

    private suspend fun <T> timed(what: String, work: suspend () -> T): T {
        val start = System.nanoTime()
        return work().also { Log.i("StoreOnAPhoneTest", "$what: ${(System.nanoTime() - start) / 1_000_000} ms") }
    }

    @Test
    fun aRecordGoesFromJoiningToTheReceipt() = runBlocking<Unit> {
        val engine = join()
        val vault = engine.vault
        val photo = madeUp(700_000)
        val record = engine.draft("Test Household")
        vault.files.add(record, "photo.jpg", "image/jpeg", photo.inputStream(), photo.size.toLong())
        timed("finishing a record with a photo") { engine.finalise(record) }
        engine.sendNow()
        assertEquals(record, vault.records.list(State.SENT).single().id)
        val received = server.packages.records.values.single()
        assertArrayEquals(photo, received.files.single().bytes)

        vault.lock()
        assertThrows(DeviceError::class.java) { runBlocking { vault.records.open(record) } }
        val wrong = assertThrows(DeviceError::class.java) { runBlocking { vault.unlock(BAD_PIN) } }
        assertEquals(DeviceError.Code.WRONG_PIN, wrong.code)
        timed("opening with the PIN") { vault.unlock(GOOD_PIN) }
        assertTrue("Test Household" in vault.records.open(record).answers.xml)
    }

    @Test
    fun aClosedAppFindsEverythingAgain() = runBlocking<Unit> {
        val record = join().draft("Test Household")
        device.stop()
        device = newDevice()
        device.start()
        val person = device.people.value.single()
        assertEquals("Test Collector", person.name)
        val vault = device.engine(person.id).vault
        assertFalse(vault.unlocked.value)
        vault.unlock(GOOD_PIN)
        assertEquals(record, vault.records.list(State.DRAFT).single().id)
    }

    @Test
    fun nothingReadableIsInTheFiles() = runBlocking<Unit> {
        val engine = join()
        val record = engine.draft("Zebra-Quartz-Name")
        engine.vault.files.add(record, "zebra.txt", "text/plain", "Zebra-Quartz-File".byteInputStream())
        device.stop()
        val words = listOf("Zebra-Quartz", "zebra.txt", "Household visit", "Test Collector", "survey.example.org")
        for (file in File(context.noBackupFilesDir, "databases").walk().filter { it.isFile }) {
            val text = file.readBytes().toString(Charsets.ISO_8859_1)
            for (word in words) assertFalse("$word stands in ${file.name}", word in text)
        }
    }

    @Test
    fun aLongListOpensAndALargeFileFits() = runBlocking<Unit> {
        val engine = join()
        val vault = engine.vault
        timed("beginning $MANY records") { repeat(MANY) { engine.draft("Test Household $it") } }
        assertEquals(MANY, timed("reading $MANY records") { vault.records.list(State.DRAFT) }.size)
        vault.lock()
        vault.unlock(GOOD_PIN)
        assertEquals(MANY, timed("reading them again after a lock") { vault.records.list(State.DRAFT) }.size)

        val record = engine.draft("Test Household with a film")
        val film = timed("storing a film of ${LARGE shr 20} MiB") {
            vault.files.add(record, "film.mp4", "video/mp4", madeUpStream(LARGE), LARGE)
        }
        val hash = timed("reading it again") {
            val hash = MessageDigest.getInstance("SHA-256")
            DigestInputStream(vault.files.content(film.id).stream(), hash).use { it.copyTo(Nowhere) }
            hash.digest()
        }
        val whole = MessageDigest.getInstance("SHA-256")
        DigestInputStream(madeUpStream(LARGE), whole).use { it.copyTo(Nowhere) }
        assertArrayEquals(whole.digest(), hash)
    }

    private object Nowhere : OutputStream() {
        override fun write(b: Int) = Unit

        override fun write(b: ByteArray, off: Int, len: Int) = Unit
    }

    private companion object {
        const val MANY = 2000
        const val LARGE = 40L shl 20
    }
}
