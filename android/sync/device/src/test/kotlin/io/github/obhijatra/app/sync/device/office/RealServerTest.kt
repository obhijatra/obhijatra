// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.BackgroundResult
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.str
import io.github.obhijatra.app.sync.device.sync.PALM
import io.github.obhijatra.app.sync.device.sync.ShownRow
import io.github.obhijatra.app.sync.device.sync.newTree
import io.github.obhijatra.app.sync.device.sync.newTreeForm
import io.github.obhijatra.app.sync.device.sync.noise
import io.github.obhijatra.app.sync.device.sync.readLink
import io.github.obhijatra.app.sync.device.sync.readTyped
import io.github.obhijatra.app.sync.device.sync.visit
import io.github.obhijatra.app.sync.device.sync.visitForm
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.io.File
import java.nio.file.Files
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test

/**
 * The whole way with the real server: from a code to a corrected record. The program is the one that the
 * environment variable OBHIJATRA_BIN names.
 */
class RealServerTest {
    private val folder: File by lazy { Files.createTempDirectory("real-server").toFile() }
    private lateinit var server: RealServer
    private lateinit var phone: RealPhone
    private lateinit var device: Device
    private lateinit var engine: SyncEngine
    private val office get() = server.office
    private val vault get() = engine.vault
    private val photo = noise(1_500_000)
    private val home = HomeVisit("home-visit")

    @Before
    fun start() {
        val program = System.getProperty("OBHIJATRA_BIN")
        assumeTrue("OBHIJATRA_BIN names no server program", program != null)
        server = RealServer(program, File(folder, "server").apply { mkdirs() })
        phone = RealPhone(File(folder, "phone"))
        device = phone.app()
    }

    @After
    fun stop() {
        if (::device.isInitialized) runBlocking { device.stop() }
        if (::server.isInitialized) server.close()
        folder.deleteRecursively()
    }

    private suspend fun join(collector: Collector) {
        device.start()
        engine = device.createVault(device.enrol(readLink(collector.link)).id, GOOD_PIN)
        send()
    }

    /** "Send now", again and again until everything is through. Every time the connection is measured first. */
    private suspend fun send() = withTimeout(180.seconds) {
        do {
            val state = engine.sendNow(overMobileData = true)
        } while (state.unsent > state.attention || state.formFilesMissing > 0 || state.error != null)
        // What the server made of the records that it has just received.
        engine.sendNow(overMobileData = true)
    }

    private class Made(val id: String, val instance: String)

    private suspend fun record(form: String, xml: (instance: String) -> String): Made {
        val instance = "uuid:${uuid()}"
        val version = checkNotNull(vault.library.form(form)?.ready)
        val id = vault.newDraft(form, version, xml(instance), "Made up", instance = instance)
        engine.finalise(id)
        return Made(id, instance)
    }

    private suspend fun homeVisit(
        form: String,
        name: String,
        age: Int,
        photo: ByteArray = this.photo,
        corrects: Made? = null
    ): Made {
        val instance = "uuid:${uuid()}"
        val version = checkNotNull(vault.library.form(form)?.ready)
        val xml = home.record(instance, name, age, corrects?.instance)
        val id = vault.newDraft(form, version, xml, name, corrects = corrects?.id, instance = instance)
        if (corrects == null) vault.addFile(id, "photo.jpg", photo)
        engine.finalise(id)
        return Made(id, instance)
    }

    private suspend fun summary(made: Made): RecordSummary = vault.records.open(made.id).summary

    private suspend fun table(version: String): List<List<String>> =
        checkNotNull(vault.library.attachment(version, "trees.csv")).use { it.readBytes() }
            .decodeToString().trimEnd().split("\r\n").drop(1).map { it.split(',') }

    @Test
    fun `from a code to a record that the office has accepted`() = runBlocking {
        val holder = TestIdentity.make()
        val trees = office.list("trees", "tree_name", "height")
        office.addRow(trees, "Old oak", mapOf("tree_name" to "Old oak", "height" to "12"))
        val map = noise(400_000, seed = 3)
        val files = listOf(OfficeFile("trees.csv", trees), OfficeFile("map.jpg", map))
        val visits = office.form("Home visit", home.xform, files)
        val secret = office.form("Health", HomeVisit("health").xform, holders = listOf(holder.recipient))
        val collector = office.collector("Made-up Collector")

        // She types the code, compares the fingerprint, and only then the code is sent.
        val typed = readTyped(server.address, collector.code.lowercase())
        assertFails(Code.NOT_COMPARED) { device.enrol(typed) }
        val found = device.findSite(typed)
        assertEquals(Office.NAME, found.name)
        device.start()
        engine = device.createVault(device.enrol(found.link).id, GOOD_PIN)
        send()
        assertEquals("Made-up Collector", device.people.first { it.isNotEmpty() }.single().name)

        val ready = vault.library.forms().associate { it.id to it.ready }
        assertEquals(setOf(visits, secret), ready.filterValues { it != null }.keys)
        val version = checkNotNull(ready[visits])
        assertEquals(home.xform, vault.library.xform(version))
        assertArrayEquals(map, vault.library.attachment(version, "map.jpg")?.use { it.readBytes() })
        assertEquals(listOf("Old oak", "12"), table(version).single().takeLast(2))

        // The answers of one form only the holder of its key can read, and she is asked about that key.
        val asked = checkNotNull(vault.library.form(secret))
        assertEquals(KeyQuestion.FIRST, asked.question)
        vault.library.acceptSealing(secret, checkNotNull(asked.sealingChange))
        val visit = homeVisit(visits, "রহিমা", 41)
        val hidden = homeVisit(secret, "Nobody may know", 5)
        send()
        for (made in listOf(visit, hidden)) assertEquals(State.SENT to "", summary(made).run { state to reason })
        val arrived = office.records(visits).single()
        assertEquals("রহিমা", arrived.title)
        assertEquals(1L to 0L, arrived.files to arrived.filesMissing)
        assertArrayEquals(photo, office.file(arrived, "photo.jpg"))
        val sealed = office.records(secret).single()
        assertTrue(sealed.sealed && "Nobody" !in sealed.title)
        val opened = parseStrictObject(holder.open(office.content(sealed)))
        assertEquals(vault.records.open(hidden.id).answers.xml, opened.str("instance"))

        // The office has a question. She hears of it and corrects the age; the photo does not go again.
        office.review(arrived, "has_issues", "Is she really 41?")
        send()
        summary(visit).run {
            assertEquals("has_issues" to "Is she really 41?", review to note)
            assertTrue(mayCorrect)
        }
        val before = phone.sentBytes
        val better = homeVisit(visits, "রহিমা", 14, corrects = visit)
        send()
        assertTrue(phone.sentBytes - before < 100_000)
        assertEquals(State.SENT to "", summary(better).run { state to reason })
        val corrected = office.records(visits).single()
        assertEquals(arrived.id to 2L, corrected.id to corrected.revision)
        assertTrue("<age>14</age>" in office.content(corrected).decodeToString())
        assertArrayEquals(photo, office.file(corrected, "photo.jpg"))

        office.review(corrected, "approved")
        send()
        assertEquals("approved", summary(better).review)
        assertNull(engine.state.value.error)
    }

    @Test
    fun `changes of a shared list are carried out, over a line that loses four of ten requests`() = runBlocking {
        val trees = office.list("trees", "tree_name", "height")
        office.addRow(trees, "Old oak", mapOf("tree_name" to "Old oak", "height" to "12"))
        val new = office.form("New tree", newTreeForm)
        val visits = office.form("Visit a tree", visitForm, listOf(OfficeFile("trees.csv", trees)))
        val homes = office.form("Home visit", home.xform)
        join(office.collector("Made-up Collector"))
        phone.lostOfTen = 4
        val version = checkNotNull(vault.library.form(visits)?.ready)

        record(new) { newTree(PALM, "Young palm", "2").withInstance(it) }
        for ((label, height) in listOf("Young palm 2 m" to "3", "Old oak" to "13")) {
            val row = table(version).single { it[1] == label }
            record(visits) { visit(row[0], height, ShownRow(row[2], row[3], row[4])).withInstance(it) }
        }
        val visited = List(4) { homeVisit(homes, "Person $it", it, noise(200_000, seed = it)) }
        send()
        send()
        assertEquals(visited.size, office.records(homes).size)
        assertEquals(0L, office.records(homes).sumOf { it.filesMissing })
        val rows = office.rows(trees)
        assertEquals(mapOf("tree_name" to "Old oak", "height" to "13"), rows["Old oak"])
        assertEquals(mapOf("tree_name" to "Young palm", "height" to "3"), rows["Young palm 2 m"])
        // The server has dealt with all of it, so these are its own rows now.
        val shown = table(version).associate { it[1] to listOf(it[2], it[3], it.last()) }
        assertEquals(mapOf("Old oak" to listOf("2", "2", "13"), "Young palm 2 m" to listOf("2", "2", "3")), shown)
    }

    private fun String.withInstance(instance: String) =
        replace("</meta></data>", "<instanceID>$instance</instanceID></meta></data>")

    @Test
    fun `a phone that was taken off the list hands in what was finished, and a wiped one leaves nothing`() =
        runBlocking {
            val homes = office.form("Home visit", home.xform)
            val collector = office.collector("Made-up Collector")
            join(collector)
            val first = office.devices().single()
            office.revoke(first)
            val late = homeVisit(homes, "Finished before", 30)
            withTimeout(60.seconds) { while (engine.sendNow(true).unsent > 0) delay(100) }
            assertEquals("device_revoked", engine.state.value.refused)
            assertEquals(State.SENT to "device_revoked", summary(late).run { state to reason })
            assertTrue(office.records(homes).isEmpty())
            assertEquals("device_revoked", office.records(homes, aside = true).single().quarantine)

            // With another code she goes on where she was, and takes what she had along.
            val old = vault.person
            join(office.newCode(collector.id))
            assertEquals(listOf(old), device.earlier(vault.person).map { it.id })
            device.openEarlier(old, GOOD_PIN)
            device.bringOver(old, vault.person)
            assertEquals(listOf(late.id), vault.records.list(State.SENT).map { it.id })

            // The app is closed. In the background it sends the last record and obeys, without a PIN.
            device.stop()
            phone.network.facts.value = phone.network.facts.value.copy(offline = true)
            device = phone.app()
            engine = device.engine(vault.person)
            vault.unlock(GOOD_PIN)
            homeVisit(homes, "The last one", 31, noise(200_000))
            vault.lock()
            office.order(office.devices().single { it != first }, "wipe")
            phone.network.facts.value = phone.network.facts.value.copy(offline = false)
            withTimeout(60.seconds) { while (device.sendInBackground() == BackgroundResult.LATER) delay(500) }
            assertEquals("The last one", office.records(homes).single().title)
            withTimeout(10.seconds) { while (phone.databases.names().size > 1) delay(50) }
            assertEquals(1, phone.keys.names().size)
        }

    @Test
    fun `an order to lock closes the app, and a message arrives`() = runBlocking {
        join(office.collector("Made-up Collector"))
        office.sendMessage("Meeting", "Tomorrow at nine")
        send()
        assertEquals(1, vault.library.unread().size)
        office.order(office.devices().single(), "lock")
        engine.sendNow()
        assertEquals(false, vault.unlocked.value)
        vault.unlock(GOOD_PIN)
        send()
        assertEquals(true, vault.unlocked.value)
    }
}
