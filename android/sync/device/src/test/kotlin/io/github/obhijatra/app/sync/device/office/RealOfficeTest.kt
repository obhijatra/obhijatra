// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.core.crypto.verifySelfSigned
import io.github.obhijatra.app.core.network.MadeUpOffice
import io.github.obhijatra.app.core.network.OfficeServer
import io.github.obhijatra.app.core.network.OkHttpHttp
import io.github.obhijatra.app.core.network.answering
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import io.github.obhijatra.app.sync.device.sync.noise
import io.github.obhijatra.app.sync.device.sync.readLink
import io.github.obhijatra.app.sync.device.sync.readTyped
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.io.File
import java.io.OutputStream
import java.nio.file.Files
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test

/**
 * An office without internet, with the real server and real certificates: the server has made its own. Nobody has
 * installed anything on the phone. The program is the one that the environment variable OBHIJATRA_BIN names.
 */
class RealOfficeTest {
    private val folder: File by lazy { Files.createTempDirectory("real-office").toFile() }
    private val port = ServerProgram.freePort()
    private val address = "https://127.0.0.1:$port"
    private var running: AutoCloseable? = null
    private lateinit var office: Office
    private lateinit var phone: RealPhone
    private lateinit var device: Device
    private lateinit var engine: SyncEngine
    private lateinit var form: String
    private val home = HomeVisit("home-visit")

    @Before
    fun start() {
        assumeTrue("OBHIJATRA_BIN names no server program", System.getProperty("OBHIJATRA_BIN") != null)
        office = open("server")
        form = office.form("Home visit", home.xform)
        phone = RealPhone(File(folder, "phone"))
        device = phone.app()
        runBlocking { device.start() }
    }

    @After
    fun stop() {
        if (::device.isInitialized) runBlocking { device.stop() }
        running?.close()
        folder.deleteRecursively()
    }

    /** The server whose data is in this folder begins to work at the one address, unless another [port] is named. */
    private fun serve(name: String, port: Int = this.port, vararg more: String): ServerProgram {
        running?.close()
        val data = File(folder, name).apply { mkdirs() }
        val options = arrayOf("--office", "127.0.0.1", "--office-page", "off", *more)
        return ServerProgram(System.getProperty("OBHIJATRA_BIN"), data, port, *options).also { running = it }
    }

    /** The same for a new one, and somebody sets it up. */
    private fun open(name: String): Office {
        val code = serve(name).said("code=([A-Z0-9]{5}-[A-Z0-9]{5})")
        return Office.setUp(address, code, withItsOwnCertificate(OkHttpHttp(), address))
    }

    /** Somebody answers at the one address who has a certificate for it, but not from this office. */
    private fun stranger(answer: OutputStream.(String) -> Unit): OfficeServer {
        running?.close()
        return OfficeServer(MadeUpOffice("Obhijatra 127.0.0.1").chain, port, answer).also { running = it }
    }

    private suspend fun join(link: EnrolmentLink) {
        engine = device.createVault(device.enrol(link).id, GOOD_PIN)
        engine.sendNow()
    }

    private suspend fun record(name: String) {
        val instance = "uuid:${uuid()}"
        val version = checkNotNull(engine.vault.library.form(form)?.ready)
        val id = engine.vault.newDraft(form, version, home.record(instance, name, 41), name, instance = instance)
        engine.vault.addFile(id, "photo.jpg", noise(300_000))
        engine.finalise(id)
    }

    /** "Send now", until everything is through. */
    private suspend fun send() = withTimeout(60.seconds) {
        do {
            val state = engine.sendNow(overMobileData = true)
        } while (state.unsent > 0 || state.error != null)
    }

    /** The same for somebody to whom the server has nothing more to say, so that an error stays. */
    private suspend fun handIn() = withTimeout(60.seconds) {
        while (engine.sendNow(overMobileData = true).unsent > 0) delay(100)
    }

    /** Anybody in the same network can ask for this. */
    private suspend fun siteAt(address: String): String {
        val said = parseStrictObject(OkHttpHttp().askUnchecked(address).decodeToString())["site"].asText().orEmpty()
        return checkNotNull(verifySelfSigned(said, Kind.SITE)).payload["id"].asText().orEmpty()
    }

    private fun arrived() = office.records(form).map { it.title to it.filesMissing }.sortedBy { it.first }

    @Test
    fun `everything works there, also when the server gets a new certificate or a new authority`() = runBlocking {
        join(readLink(office.collector("First").link))
        record("Rahima")
        send()
        assertEquals(1, phone.questions)
        val first = engine

        val found = device.findSite(readTyped("127.0.0.1:$port", office.collector("Second").code))
        assertEquals(Office.NAME to address, found.name to found.url)
        join(found.link)
        record("Karim")
        send()
        assertEquals(listOf("Karim" to 0L, "Rahima" to 0L), arrived())

        // It starts again and has a new certificate below the same authority. Nobody needs to ask.
        phone.questions = 0
        serve("server")
        record("Salma")
        send()
        assertEquals(0, phone.questions)

        // The office keeps a copy, and then the server has to make a new authority.
        running?.close()
        File(folder, "server").copyRecursively(File(folder, "copy"))
        assertTrue(File(folder, "server/data/certificates/office").delete())
        serve("server")
        record("Jamal")
        send()
        assertEquals(1, phone.questions)
        // The other person at the same site has it from this one.
        engine = first
        record("Rokeya")
        send()
        assertEquals(1, phone.questions)
        assertEquals(listOf("Jamal", "Karim", "Rahima", "Rokeya", "Salma"), arrived().map { it.first })

        // Whoever has got hold of the copy has the site's key and the old authority, and is refused all the same.
        serve("copy")
        record("Nobody may know")
        assertEquals(Code.CERTIFICATE_UNKNOWN, engine.sendNow(overMobileData = true).error)
        assertEquals(1, engine.state.value.unsent)
        serve("server")
        send()
        assertEquals(6, arrived().size)
    }

    @Test
    fun `whoever else answers at that address hears nothing but the one question`() = runBlocking {
        val collector = office.collector("First")
        join(readLink(collector.link))
        record("Rahima")
        send()
        val next = office.collector("Second")
        val real = OkHttpHttp().askUnchecked(address).decodeToString()

        suspend fun assertHearsNothing(strange: OfficeServer) {
            record("Nobody may know")
            assertEquals(Code.CERTIFICATE_UNKNOWN, engine.sendNow(overMobileData = true).error)
            assertFails(Code.CERTIFICATE_UNKNOWN) { device.enrol(readLink(next.link)) }
            assertFails(Code.CERTIFICATE_UNKNOWN) { device.findSite(readTyped("127.0.0.1:$port", next.code)) }
            // Once for each of these, and perhaps once more from the app that works by itself.
            assertTrue("${strange.heard.size} questions", strange.heard.size in 3..5)
            for ((_, head) in strange.heard) {
                assertEquals("GET /osp/v1/site HTTP/1.1", head.lineSequence().first())
                assertTrue(head, listOf("Obhijatra-", "Cookie", next.code, collector.code).none { it in head })
            }
        }
        // He passes on what the real server says, word for word.
        assertHearsNothing(stranger(answering(real)))
        // He never stops talking.
        assertHearsNothing(
            stranger {
                write("HTTP/1.1 200 OK\r\n\r\n".encodeToByteArray())
                while (true) write(ByteArray(10_000))
            }
        )

        // Another office with the same address, its own authority and its own key.
        val other = open("other")
        assertEquals(Code.CERTIFICATE_UNKNOWN, engine.sendNow(overMobileData = true).error)
        assertFails(Code.WRONG_SITE) { device.enrol(readLink(next.link)) }
        assertEquals(emptyList<String>(), other.devices())

        // Back at the right one, everything arrives.
        serve("server")
        send()
        assertNull(engine.state.value.error)
        assertEquals(3, arrived().size)
        join(readLink(next.link))
        assertEquals(2, office.devices().size)
    }

    /** All that he was asked, and everybody who is asked may hear that. */
    private val OfficeServer.asked get() = heard.map { (_, request) -> request.lineSequence().first() }.toSet()

    @Test
    fun `a false code with the ID of this office does not put somebody else in its place`() = runBlocking {
        join(readLink(office.collector("First").link))
        record("Rahima")
        send()
        val impostor = Impostor(siteAt(address))
        val his = impostor.standAt(ServerProgram.freePort())
        val link = impostor.link()
        assertFails(Code.NEW_KEY) { device.enrol(link) }
        val newKey = device.findSite(link).newKey
        assertEquals(Office.NAME, newKey?.knownAs)
        assertEquals(setOf("GET /osp/v1/site HTTP/1.1"), his.asked)

        // He is in the same network and takes the address of the office. Nobody at the phone does anything.
        running?.close()
        impostor.standAt(port).use {
            record("Karim")
            assertEquals(Code.CERTIFICATE_UNKNOWN, engine.sendNow(overMobileData = true).error)
            assertEquals(1, engine.state.value.unsent)
            assertEquals(setOf("GET /osp/v1/site HTTP/1.1"), it.asked)
        }
        serve("server")
        send()
        assertEquals(listOf("Karim", "Rahima"), arrived().map { it.first })

        // Nothing but the question has stopped him. After a yes this phone believes him when he signs for a record.
        his.use { device.createVault(device.enrol(link, newKey).id, GOOD_PIN) }
        running?.close()
        impostor.standAt(port).use {
            record("Salma")
            handIn()
        }
        serve("server")
        engine.sendNow(overMobileData = true)
        assertEquals(listOf("Karim", "Rahima"), arrived().map { it.first })
    }

    /** The old address is gone, so only whoever answers at the new one can say that there is a new authority. */
    @Test
    fun `a phone finds the server at the next address that it has named, also with a new authority`() = runBlocking {
        join(readLink(office.collector("First").link))
        val other = generateSequence { ServerProgram.freePort() }.first { it != port }
        val next = "https://127.0.0.1:$other"
        serve("server", port, "--url", next)
        record("Rahima")
        send()
        assertEquals(address, engine.vault.personRow().url)

        running?.close()
        phone.questions = 0
        assertTrue(File(folder, "server/data/certificates/office").delete())
        serve("server", other)
        record("Karim")
        send()
        assertEquals(next, engine.vault.personRow().url)
        assertEquals(1, phone.questions)
        office = office.movedTo(next, withItsOwnCertificate(OkHttpHttp(), next))
        assertEquals(listOf("Karim" to 0L, "Rahima" to 0L), arrived())
    }

    /** With the program's own command for that. */
    @Test
    fun `a stolen key is replaced with one question, and what waits at the site arrives`() = runBlocking {
        join(readLink(office.collector("First").link))
        val first = engine
        changeSigningKey("--stolen")
        // The phone cannot tell the server with its new key from somebody else, and keeps what it has.
        record("Rahima")
        engine.sendNow(overMobileData = true)
        assertEquals(1, first.state.value.unsent)

        val link = readLink(office.collector("Second").link)
        assertFails(Code.NEW_KEY) { device.enrol(link) }
        assertEquals(1, office.devices().size)
        engine = device.createVault(device.enrol(link, device.findSite(link).newKey).id, GOOD_PIN)
        engine.sendNow()
        record("Karim")
        send()
        // The first one needs a new code to hear anything, and can hand in all the same what is finished.
        engine = first
        handIn()
        assertEquals(listOf("Karim" to 0L, "Rahima" to 0L), arrived())
        // Everybody after that is not asked any more.
        assertNull(device.findSite(readTyped("127.0.0.1:$port", office.collector("Third").code)).newKey)
    }

    /** What an administrator types at the server, which goes on working meanwhile. */
    private fun changeSigningKey(vararg options: String) {
        val data = File(folder, "server")
        val command = listOf(System.getProperty("OBHIJATRA_BIN"), "change-signing-key", *options) +
            listOf("--data", "$data/data", "--keys", "$data/keys.json")
        val said = File(folder, "said.log")
        assertEquals(0, ProcessBuilder(command).redirectErrorStream(true).redirectOutput(said).start().waitFor())
    }
}
