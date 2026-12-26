// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

import io.github.obhijatra.app.core.network.OkHttpHttp
import io.github.obhijatra.app.sync.device.AboutDevice
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceOptions
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.JdbcDatabases
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.phone.TestKeys
import io.github.obhijatra.app.sync.device.phone.TestNetwork
import io.github.obhijatra.app.sync.device.vault.cheapCost
import java.io.File
import java.io.IOException
import java.net.ServerSocket
import java.util.concurrent.TimeUnit
import kotlin.random.Random
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob

/** The real server program with an empty database, on a port of this computer. */
internal class RealServer(program: String, folder: File) : AutoCloseable {
    private val log = File(folder, "server.log")

    // The program writes its address into its links, so the port has to be known before.
    private val port = ServerSocket(0).use { it.localPort }
    val address = "http://localhost:$port"
    private val process: Process = ProcessBuilder(
        listOf(program, "serve", "--listen", "127.0.0.1:$port", "--url", address) +
            listOf("--data", "$folder/data", "--keys", "$folder/keys.json")
    ).redirectError(log).redirectOutput(ProcessBuilder.Redirect.DISCARD).start()

    val office: Office

    init {
        try {
            said("ready address=(\\S+)")
            office = Office.setUp(address, said("code=([A-Z0-9]{5}-[A-Z0-9]{5})"))
        } catch (e: Throwable) {
            close()
            throw e
        }
    }

    /** Waits until the server has written this in its log. */
    private fun said(what: String): String {
        repeat(400) {
            Regex(what).find(log.readText())?.let { return it.groupValues[1] }
            check(process.isAlive) { "The server has ended: ${log.readText()}" }
            Thread.sleep(50)
        }
        error("The server did not say $what")
    }

    override fun close() {
        process.destroy()
        if (!process.waitFor(20, TimeUnit.SECONDS)) process.destroyForcibly()
    }
}

/** A phone with the time of this computer, and a real connection that a test can make bad. */
internal class RealPhone(folder: File) : Phone {
    override val databases = JdbcDatabases(folder)
    override val keys = TestKeys()
    override val network = TestNetwork()
    private val dice = Random(1)

    /** Of ten requests so many are lost, half of them on the way back. */
    @Volatile
    var lostOfTen = 0

    @Volatile
    var sentBytes = 0L
        private set
    private val connection = OkHttpHttp(plainHttpHosts = setOf("localhost"))

    override val http = object : Http {
        override suspend fun send(request: HttpRequest): HttpAnswer {
            val isLost = dice.nextInt(10) < lostOfTen
            if (isLost && dice.nextBoolean()) throw IOException("lost on the way there")
            sentBytes += request.body?.size ?: 0
            val answer = connection.send(request)
            if (!isLost) return answer
            answer.close()
            throw IOException("lost on the way back")
        }
    }

    override fun now(): Long = System.currentTimeMillis()

    override fun elapsed(): Long = System.nanoTime() / 1_000_000

    override fun random(): Double = dice.nextDouble()

    override fun freeSpace(): Long = 10L shl 30

    fun app(): Device {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val about = AboutDevice("Android 10", "Made-up phone")
        return Device(this, scope, DeviceOptions("0.1.0", about, { "bn" }, pinCost = cheapCost))
    }
}
