// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import java.io.File
import java.io.IOException
import kotlin.random.Random
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.TestCoroutineScheduler

/**
 * A made-up phone. Its clock is the virtual one of the test, so a delay() of an hour takes no time, and both
 * clocks have moved on by an hour after it. What a delay() cannot do has functions here: a clock that is set, a
 * phone that sleeps, an app that dies.
 *
 * @param disk where its databases work. A real phone never does it on the thread of whoever asks.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class TestPhone(
    val folder: File,
    private val scheduler: TestCoroutineScheduler,
    override val keys: TestKeys = TestKeys(),
    seed: Int = 1,
    private val disk: CoroutineDispatcher = Dispatchers.Unconfined
) : Phone {
    override var databases = JdbcDatabases(folder, disk)
        private set

    /** Nobody answers until a test puts a made-up server here. */
    @Volatile
    override var http: Http = object : Http {
        override suspend fun send(request: HttpRequest): HttpAnswer = throw IOException("no connection")
    }
    override val network = TestNetwork()

    /** What [freeSpace] says. That nothing fits any more is played by the fault of [databases]. */
    @Volatile
    var space = 10L shl 30
    private val dice = Random(seed)
    private var clock = START
    private var slept = 0L
    private var started = -5 * DAY

    override fun now(): Long = clock + slept + scheduler.currentTime

    override fun elapsed(): Long = slept + scheduler.currentTime - started

    override fun random(): Double = dice.nextDouble()

    override fun freeSpace(): Long = space

    /** Time passes, but no timer runs: the phone is asleep, or the app is not there. */
    fun sleep(ms: Long) {
        slept += ms
    }

    /** Somebody sets the clock forward, or back. */
    fun setClock(byMs: Long) {
        clock += byMs
    }

    /** The phone is switched off and on again. The app is to be started again as well; see [appDied]. */
    fun reboot() {
        started = slept + scheduler.currentTime
    }

    /** The app has died, or was closed, and starts again on the same files. */
    fun appDied() {
        databases.abandon()
        databases = JdbcDatabases(folder, disk)
    }

    /** Another phone that goes on from this moment, with a copy of the files. None may be open. */
    fun copyTo(folder: File): TestPhone {
        this.folder.copyRecursively(folder)
        return TestPhone(folder, scheduler, keys.copy(), disk = disk).also {
            it.clock = clock
            it.slept = slept
            it.started = started
        }
    }

    companion object {
        /** 1 December 2026, 06:00 UTC. */
        const val START = 1_796_104_800_000L
        private const val DAY = 24 * 3_600_000L
    }
}

/** The phone is on Wi-Fi until a test says otherwise. */
class TestNetwork : Network {
    override val facts = MutableStateFlow(NetworkFacts(offline = false, metered = false, id = "wifi-1"))

    /** The host from which the phone keeps the app. */
    var closedTo: String? = null

    /** The hosts about which the app has asked. */
    val asked = mutableListOf<String>()

    override suspend fun keepsAppFrom(host: String): Boolean {
        asked += host
        return host == closedTo
    }
}
