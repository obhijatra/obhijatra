// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import java.io.DataInputStream
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.InetAddress
import java.net.Socket
import java.security.Principal
import java.security.PrivateKey
import java.util.concurrent.CopyOnWriteArrayList
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLEngine
import javax.net.ssl.X509ExtendedKeyManager
import kotlin.concurrent.thread

/** TLS with exactly these certificates, the server's own first, whether they belong together or not. */
fun tlsShowing(chain: List<MadeUp>): SSLContext = SSLContext.getInstance("TLS").apply {
    init(arrayOf(Shown(chain)), null, null)
}

/** Shows what it was given. Java's own managers of keys refuse a chain that does not fit together. */
private class Shown(private val chain: List<MadeUp>) : X509ExtendedKeyManager() {
    private val kind = chain[0].keys.private.algorithm

    private fun nameFor(type: String) = "own".takeIf { type.startsWith(kind) }

    override fun chooseServerAlias(type: String, issuers: Array<Principal>?, socket: Socket?) = nameFor(type)

    override fun chooseEngineServerAlias(type: String, issuers: Array<Principal>?, engine: SSLEngine?) = nameFor(type)

    override fun getServerAliases(type: String, issuers: Array<Principal>?) =
        listOfNotNull(nameFor(type)).toTypedArray()

    override fun getCertificateChain(alias: String) = chain.map { it.certificate }.toTypedArray()

    override fun getPrivateKey(alias: String): PrivateKey = chain[0].keys.private

    override fun chooseClientAlias(types: Array<String>, issuers: Array<Principal>?, socket: Socket?) = null

    override fun getClientAliases(type: String, issuers: Array<Principal>?) = null
}

/** An answer of 200 with this text, after which the connection stays open. */
fun answering(body: String): OutputStream.(String) -> Unit = {
    write("HTTP/1.1 200 OK\r\nContent-Length: ${body.encodeToByteArray().size}\r\n\r\n$body".encodeToByteArray())
}

/**
 * Somebody who answers on this machine with the certificates of [chain], and notes every word that he can read.
 * [answer] writes the answer to a request, which it is given as it came: the head, and a byte of the body in every
 * letter after it.
 */
class OfficeServer(
    chain: List<MadeUp>,
    port: Int = 0,
    private val answer: OutputStream.(request: String) -> Unit = answering("hello")
) : AutoCloseable {
    private val listening =
        tlsShowing(chain).serverSocketFactory.createServerSocket(port, 5, InetAddress.getByName("127.0.0.1"))

    private val clients = CopyOnWriteArrayList<Socket>()

    /** The requests that were heard, by the connection on which they came. */
    val heard: MutableList<Pair<Int, String>> = CopyOnWriteArrayList()

    val port: Int = listening.localPort
    val url: String = "https://localhost:${listening.localPort}"

    private val accepting = thread(isDaemon = true) {
        var number = 0
        try {
            while (true) {
                val client = listening.accept()
                val own = number++
                thread(isDaemon = true) { serve(own, client) }
            }
        } catch (_: IOException) {
            // The test is over.
        }
    }

    private fun serve(number: Int, client: Socket) = try {
        clients += client
        client.use {
            while (true) {
                val head = headOf(it.getInputStream()) ?: break
                val request = head + bodyOf(head, it.getInputStream())
                heard += number to request
                it.getOutputStream().apply { answer(request) }.flush()
            }
        }
    } catch (_: IOException) {
        // The other side has refused these certificates, or has heard enough.
    }

    /** Up to the empty line, or null when nothing came. */
    private fun headOf(input: InputStream): String? {
        val head = StringBuilder()
        while (!head.endsWith("\r\n\r\n")) {
            val next = input.read()
            if (next < 0) return null
            head.append(next.toChar())
        }
        return head.toString()
    }

    private fun bodyOf(head: String, input: InputStream): String {
        val size = Regex("(?i)\\r\\ncontent-length: (\\d+)").find(head)?.groupValues?.get(1)?.toInt() ?: 0
        val body = ByteArray(size)
        DataInputStream(input).readFully(body)
        return body.toString(Charsets.ISO_8859_1)
    }

    /** Nobody answers here any more, and the connections break. Another one may take the port at once. */
    override fun close() {
        listening.close()
        // The port stays taken until whoever waits for the next client has noticed.
        accepting.join()
        clients.forEach(Socket::close)
    }
}
