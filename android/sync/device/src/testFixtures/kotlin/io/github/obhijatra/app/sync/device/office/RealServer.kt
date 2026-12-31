// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

import java.io.File
import java.net.ServerSocket
import java.util.concurrent.TimeUnit

/**
 * The real server program with an empty database, on a port of this computer, and the people at its office.
 *
 * @param program where the program is; tests get to know it as OBHIJATRA_BIN.
 */
class RealServer(program: String, folder: File) : AutoCloseable {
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
