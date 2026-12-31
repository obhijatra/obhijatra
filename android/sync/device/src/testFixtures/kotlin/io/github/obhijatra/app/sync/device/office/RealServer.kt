// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

import java.io.File
import java.io.IOException
import java.net.ServerSocket
import java.util.concurrent.TimeUnit

/**
 * The real server program at work on this computer, with its data in [folder]. It can be started there again, also
 * with the same [port].
 *
 * @param program where the program is; tests get to know it as OBHIJATRA_BIN.
 */
class ServerProgram(program: String, folder: File, port: Int, vararg options: String) : AutoCloseable {
    private val log = File(folder, "server.log")
    private val process: Process = ProcessBuilder(
        listOf(program, "serve", "--listen", "127.0.0.1:$port", *options) +
            listOf("--data", "$folder/data", "--keys", "$folder/keys.json")
    ).redirectError(log).redirectOutput(ProcessBuilder.Redirect.DISCARD).start()

    init {
        try {
            said("ready address=(\\S+)")
        } catch (e: Throwable) {
            close()
            throw e
        }
    }

    /** Waits until the server has written this in its log. */
    fun said(what: String): String {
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

    companion object {
        /**
         * The program writes its address into its links, so the port has to be known before. It is not one of those that
         * the system gives to connections that go out: one of the app could take it while the server starts again.
         */
        fun freePort(): Int = generateSequence { (15_000..30_000).random() }.first { port ->
            try {
                ServerSocket(port).close()
                true
            } catch (_: IOException) {
                false
            }
        }
    }
}

/** The real server program with an empty database, on a port of this computer, and the people at its office. */
class RealServer(program: String, folder: File) : AutoCloseable {
    private val port = ServerProgram.freePort()
    val address = "http://localhost:$port"
    private val running = ServerProgram(program, folder, port, "--url", address)

    val office: Office

    init {
        try {
            office = Office.setUp(address, running.said("code=([A-Z0-9]{5}-[A-Z0-9]{5})"))
        } catch (e: Throwable) {
            close()
            throw e
        }
    }

    override fun close() = running.close()
}
