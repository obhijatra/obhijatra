// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.session

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.AboutDevice
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceOptions
import io.github.obhijatra.app.sync.device.LastPerson
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.TestPhone
import io.github.obhijatra.app.sync.device.sync.ArrivingAnswer
import io.github.obhijatra.app.sync.device.sync.Change
import io.github.obhijatra.app.sync.device.sync.Line
import io.github.obhijatra.app.sync.device.sync.MadeUpServer
import io.github.obhijatra.app.sync.device.sync.readLink
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.cheapCost
import java.io.File
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.job
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestCoroutineScheduler

/**
 * Everything of the app that lies below its screens, on a made-up phone and with a made-up server. For tests of
 * screens and of what fills them. Its clock is the one of the test, so waiting takes no time.
 *
 * @param disk where the databases work, for a test that has a main thread to keep free.
 */
class MadeUpApp(
    folder: File,
    private val scheduler: TestCoroutineScheduler,
    disk: CoroutineDispatcher = Dispatchers.Unconfined
) {
    val phone = TestPhone(folder, scheduler, disk = disk)
    val server = MadeUpServer(phone::now)

    /** Everything between the phone and the server: a test may cut it, slow it down or lose answers. */
    var line: Line = { server.handle(it) }
    val last = object : LastPerson {
        override var id: String? = null
    }

    private lateinit var work: CoroutineDispatcher
    lateinit var scope: CoroutineScope
        private set
    lateinit var device: Device
        private set
    lateinit var session: Session
        private set

    init {
        phone.http = object : Http {
            override suspend fun send(request: HttpRequest): HttpAnswer = ArrivingAnswer(line(request))
        }
        open()
    }

    private fun open() {
        work = StandardTestDispatcher(scheduler)
        scope = CoroutineScope(work + SupervisorJob())
        val about = AboutDevice("Android 10", "Made-up phone")
        device = Device(phone, scope, DeviceOptions("0.1.0", about, { "en" }, work, cheapCost))
        session = Session(device, scope, last)
    }

    /** Ends the app and opens it again on the same files. Nobody has unlocked it then. */
    suspend fun openAgain() {
        scope.coroutineContext.job.cancelAndJoin()
        phone.appDied()
        open()
        session.start()
    }

    /** Puts something between the phone and the server. */
    fun between(change: Change) {
        line = change(line)
    }

    /** Takes everything between them away again. */
    fun direct() {
        line = { server.handle(it) }
    }

    /** A link with a fresh code, as in the QR code on the administrator's screen. */
    fun link(name: String = "Test Collector", account: String = uuid()): String =
        server.link(server.newCode(account, name))

    /** Somebody joins the server with the PIN [GOOD_PIN], and is working from then on. */
    suspend fun join(name: String = "Test Collector", account: String = uuid()): SyncEngine {
        session.start()
        val enrolment = device.enrol(readLink(link(name, account)))
        val engine = device.createVault(enrolment.id, GOOD_PIN)
        session.work(engine)
        engine.sendNow()
        return engine
    }
}
