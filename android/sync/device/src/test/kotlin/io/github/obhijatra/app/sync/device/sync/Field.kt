// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.AboutDevice
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceOptions
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.JdbcDatabases
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.TestPhone
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.cheapCost
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.io.File
import java.nio.file.Files
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.job
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest

/** A record that a test has made. */
internal class Made(val id: String, val instance: String)

internal const val MINUTES = 60_000L
internal const val DAYS = 24 * 60 * MINUTES

/** Contents that cannot be made smaller, different for every seed. */
internal fun noise(size: Int, seed: Int = 1): ByteArray = Random(seed).nextBytes(size)

/** Thrown wherever a dead app still tries to do something. */
internal class Died : Error("the app has died")

/** Somebody at work: a server, a phone with the app on it, and shorthands for what a person does. */
@OptIn(ExperimentalCoroutinesApi::class)
internal class Field(val test: TestScope, private val folder: File, known: MadeUpServer? = null) {
    val phone = TestPhone(folder, test.testScheduler)
    val server = known ?: MadeUpServer(phone::now)

    /** What the app did that nobody caught. A test ends with an error if there is any. */
    val crashes = mutableListOf<Throwable>()
    private val watch = CoroutineExceptionHandler { _, e -> if (!isDead) crashes += e }

    /**
     * Asked at every step: before each transaction is stored, before each use of the key store, before each request,
     * and when its answer has come. The app dies where it gives true: nothing of it happens any more.
     */
    var killer: () -> Boolean = { false }
    var isDead = false
        private set

    /** Asked before each change of a database: there is no room for it if this gives true. */
    var isDiskFull: () -> Boolean = { false }

    /** Everything between the phone and the server. */
    var line: Line = { server.handle(it) }

    /**
     * The authority of the certificate that whoever answers shows at an address inside an office; null where the
     * system vouches for it. What :core:network does with real certificates is tested there.
     */
    var shows: (url: String) -> String? = { null }

    /** Where the app has asked over a connection that it cannot check. */
    val questions = mutableListOf<String>()

    private lateinit var app: CoroutineScope
    lateinit var device: Device
        private set
    lateinit var engine: SyncEngine
    val person get() = engine.vault.person
    val vault: Vault get() = engine.vault
    val state: SyncState get() = engine.state.value

    init {
        phone.http = object : Http {
            override suspend fun send(request: HttpRequest): HttpAnswer {
                step()
                val authority = shows(request.url)
                if (authority != null && authority !in request.office.certificates) {
                    throw DeviceError(DeviceError.Code.CERTIFICATE_UNKNOWN)
                }
                return ArrivingAnswer(line(request)).also { step() }
            }

            override suspend fun askUnchecked(origin: String): ByteArray {
                step()
                questions += origin
                return line(HttpRequest("GET", "$origin/osp/v1/site")).body.also { step() }
            }
        }
        open()
    }

    private fun step() {
        if (!isDead && killer()) isDead = true
        if (isDead) throw Died()
    }

    private fun open() {
        val work = StandardTestDispatcher(test.testScheduler)
        app = CoroutineScope(work + SupervisorJob() + watch)
        // Until a transaction is stored nothing of it is there, so it makes no difference where in it the app dies.
        phone.databases.fault = { sql ->
            if (sql == "COMMIT") {
                step()
            } else if (!sql.startsWith("SELECT") && isDiskFull()) {
                throw PhoneFault(PhoneFault.Code.STORAGE_FULL)
            }
        }
        phone.keys.fault = { step() }
        val about = AboutDevice("Android 10", "Made-up phone")
        device = Device(phone, app, DeviceOptions("0.1.0", about, { "bn" }, work, cheapCost))
    }

    /** With [withNewKey] the phone knows the site with another key, and the person says yes to the new one. */
    suspend fun join(account: String = uuid(), name: String = "Test Collector", withNewKey: Boolean = false) {
        device.start()
        val link = readLink(server.link(server.newCode(account, name)))
        val enrolment = device.enrol(link, if (withNewKey) checkNotNull(device.findSite(link).newKey) else null)
        engine = device.createVault(enrolment.id, GOOD_PIN)
        sync()
    }

    /** The app is closed. */
    suspend fun close() {
        app.coroutineContext.job.cancelAndJoin()
        phone.appDied()
    }

    /** The system ends the app without a word, if it is not dead already. It is opened again on the same files. */
    suspend fun die() {
        isDead = true
        close()
        killer = { false }
        isDead = false
        open()
    }

    /** The app is closed and opened again. */
    suspend fun reopen(unlock: Boolean) {
        close()
        openAgain(unlock)
    }

    /** After [close]: the app is opened again on the same files. */
    suspend fun openAgain(unlock: Boolean) {
        val who = person
        open()
        start(who, unlock)
    }

    /** After [close]: the system wakes the app for work in the background. Nobody opens it. */
    fun wake() = open()

    /** What the app does when it opens, and then its person. */
    suspend fun start(who: String, unlock: Boolean) {
        device.start()
        engine = device.engine(who)
        if (unlock) vault.unlock(GOOD_PIN)
    }

    /** "Send now", until it is done. */
    suspend fun sync(): SyncState = engine.sendNow(overMobileData = true)

    /** Lets this much time pass. */
    suspend fun pass(ms: Long) {
        delay(ms)
        quiet()
    }

    /** Lets this much time pass while the person goes on using the app, so that it does not lock. */
    suspend fun passInUse(ms: Long) {
        for (left in ms downTo 1 step MINUTES) {
            engine.used()
            pass(minOf(left, MINUTES))
        }
    }

    /** Lets everything happen that can happen now. */
    fun quiet() = test.testScheduler.runCurrent()

    fun networkChanged(facts: NetworkFacts) {
        phone.network.facts.value = facts
        quiet()
    }

    /** The person has compared the keys of a form with their holder. */
    suspend fun accept(form: String = "form-1") {
        val change = checkNotNull(checkNotNull(vault.library.form(form)).sealingChange)
        vault.library.acceptSealing(form, change)
        quiet()
    }

    suspend fun draft(
        form: String = "form-1",
        version: String = "$form-v1",
        files: Map<String, ByteArray> = emptyMap(),
        corrects: String? = null,
        /** The answers, for the instance of this record. */
        xml: (instance: String) -> String = { "<data><name>Rahima</name></data>" }
    ): Made {
        val instance = "uuid:${uuid()}"
        val id = vault.newDraft(form, version, xml(instance), corrects = corrects, instance = instance)
        for ((name, content) in files) vault.addFile(id, name, content)
        return Made(id, instance)
    }

    /** A finished record. The connection may already be sending it. */
    suspend fun record(
        form: String = "form-1",
        version: String = "$form-v1",
        files: Map<String, ByteArray> = emptyMap(),
        corrects: String? = null,
        xml: (instance: String) -> String = { "<data><name>Rahima</name></data>" }
    ): Made = draft(form, version, files, corrects, xml).also { engine.finalise(it.id) }

    /** Puts something between the phone and the server. */
    fun between(change: Change) {
        line = change(line)
    }

    /** Takes everything between them away again. */
    fun direct() {
        line = { server.handle(it) }
    }

    /** Makes the connection so good that everything may be sent. */
    fun fast() {
        repeat(2) { engine.monitor.transfer(4L shl 20, 4000) }
        quiet()
    }

    suspend fun records(): List<RecordSummary> = vault.records.list(*RecordSummary.State.entries.toTypedArray())

    suspend fun states(): List<String> = records().map { it.state.name.lowercase() }

    suspend fun summary(id: String): RecordSummary = records().single { it.id == id }

    fun progress(record: String): RecordProgress? = state.progress[record]

    suspend fun outbox(): List<PackageRow> = vault.db.read { Tables.outbox.all(it) }.sortedBy { it.seq }

    /** The number of rows in each of these tables. */
    suspend fun counts(vararg tables: String): List<Long> = vault.db.read { tx ->
        tables.map { t -> tx.query("SELECT count(*) FROM $t") { it.long(0) }.single() }
    }

    /** Looks at the files of a store past the app, whether it is alive or not. */
    suspend fun <T> look(who: String, work: (Reader) -> T): T {
        val db = JdbcDatabases(folder).open("vault-$who")
        return try {
            db.read(work)
        } finally {
            db.close()
        }
    }

    suspend fun row(who: String = person): PersonRow = engine.vault.registry.person(who)

    /** How many requests of this kind have reached the server, for example "POST /packages". */
    fun asked(what: String): Int {
        val (method, path) = what.split(' ')
        return server.log.count { it.startsWith("$method /osp/v1$path") }
    }
}

/** The disk is full once [isFilled] says so, until [isFreed] says otherwise. Only then can anything be written. */
internal fun Field.fillDisk(isFilled: () -> Boolean = { true }, isFreed: (sql: String) -> Boolean) {
    val before = phone.databases.fault
    var isFull = true
    phone.databases.fault = { sql ->
        before(sql)
        if (isFilled() && isFreed(sql)) isFull = false
        if (isFilled() && isFull &&
            sql.substringBefore(' ') !in setOf("SELECT", "BEGIN", "COMMIT", "ROLLBACK", "PRAGMA")
        ) {
            throw PhoneFault(PhoneFault.Code.STORAGE_FULL)
        }
    }
}

/** Lets [work] happen on a phone that has not joined the server yet. Its files are gone afterwards. */
internal suspend fun TestScope.onNewPhone(server: MadeUpServer? = null, work: suspend Field.() -> Unit) {
    val folder = Files.createTempDirectory("phone").toFile()
    try {
        val field = Field(this, folder, server)
        try {
            field.work()
        } finally {
            // Otherwise its timers would go on for ever.
            field.close()
        }
        field.crashes.firstOrNull()?.let { throw it }
    } finally {
        folder.deleteRecursively()
    }
}

/** Runs a test with a phone that has not joined the server yet. */
internal fun withNewPhone(timeout: Duration = 15.seconds, test: suspend Field.() -> Unit) =
    runTest(timeout = timeout) { onNewPhone(work = test) }

/** Runs a test with somebody who has joined the server; [prepare] says what it offers. */
internal fun atWork(
    prepare: MadeUpServer.() -> Unit = { addForm("form-1") },
    timeout: Duration = 15.seconds,
    test: suspend Field.() -> Unit
) = withNewPhone(timeout) {
    server.prepare()
    join()
    test()
}
