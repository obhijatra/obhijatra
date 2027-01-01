// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import java.io.FilterInputStream
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.InetAddress
import java.net.Socket
import javax.net.ssl.HandshakeCompletedListener
import javax.net.ssl.SSLSession
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory

/**
 * TLS over which the other side can say no more than [most] bytes, whatever they are. OkHttp itself reads on without
 * end where an answer that comes in pieces says how long the next piece is. Somebody who never comes to the end of
 * that line would fill the memory of the phone within seconds, and the app would die of it.
 */
internal class LimitedTls(private val tls: SSLSocketFactory, private val most: Long) : SSLSocketFactory() {
    override fun createSocket(socket: Socket, host: String, port: Int, autoClose: Boolean): Socket =
        LimitedSocket(tls.createSocket(socket, host, port, autoClose) as SSLSocket, most)

    override fun getDefaultCipherSuites(): Array<String> = tls.defaultCipherSuites

    override fun getSupportedCipherSuites(): Array<String> = tls.supportedCipherSuites

    override fun createSocket(host: String, port: Int): Socket = unused()

    override fun createSocket(host: String, port: Int, from: InetAddress, fromPort: Int): Socket = unused()

    override fun createSocket(host: InetAddress, port: Int): Socket = unused()

    override fun createSocket(host: InetAddress, port: Int, from: InetAddress, fromPort: Int): Socket = unused()

    /** OkHttp connects by itself, and only then asks for TLS. */
    private fun unused(): Nothing = throw IOException("Only for a connection that is there already")
}

private class LimitedInput(from: InputStream, private var left: Long) : FilterInputStream(from) {
    override fun read(): Int = ByteArray(1).let { if (read(it, 0, 1) < 0) -1 else it[0].toInt() and 0xff }

    override fun read(into: ByteArray, at: Int, size: Int): Int {
        if (left == 0L) throw IOException("The answer is too long")
        return super.read(into, at, minOf(size.toLong(), left).toInt()).also { if (it > 0) left -= it }
    }
}

/** Everything but reading goes to the [whole] one as it is. */
private class LimitedSocket(private val whole: SSLSocket, most: Long) : SSLSocket() {
    /** Not earlier: Android 10 begins the handshake when it is asked for this, and OkHttp has yet to say how. */
    private val input by lazy { LimitedInput(whole.inputStream, most) }

    override fun getInputStream(): InputStream = input

    override fun getOutputStream(): OutputStream = whole.outputStream

    override fun startHandshake() = whole.startHandshake()

    override fun getSession(): SSLSession = whole.session

    override fun close() = whole.close()

    override fun isClosed() = whole.isClosed

    override fun shutdownInput() = whole.shutdownInput()

    override fun isInputShutdown() = whole.isInputShutdown

    override fun shutdownOutput() = whole.shutdownOutput()

    override fun isOutputShutdown() = whole.isOutputShutdown

    override fun setSoTimeout(ms: Int) = whole.setSoTimeout(ms)

    override fun getSoTimeout() = whole.soTimeout

    override fun getSupportedCipherSuites(): Array<String> = whole.supportedCipherSuites

    override fun getEnabledCipherSuites(): Array<String> = whole.enabledCipherSuites

    override fun setEnabledCipherSuites(suites: Array<String>) = whole.setEnabledCipherSuites(suites)

    override fun getSupportedProtocols(): Array<String> = whole.supportedProtocols

    override fun getEnabledProtocols(): Array<String> = whole.enabledProtocols

    override fun setEnabledProtocols(protocols: Array<String>) = whole.setEnabledProtocols(protocols)

    override fun addHandshakeCompletedListener(listener: HandshakeCompletedListener) =
        whole.addHandshakeCompletedListener(listener)

    override fun removeHandshakeCompletedListener(listener: HandshakeCompletedListener) =
        whole.removeHandshakeCompletedListener(listener)

    override fun setUseClientMode(isClient: Boolean) = whole.setUseClientMode(isClient)

    override fun getUseClientMode() = whole.useClientMode

    override fun setNeedClientAuth(isNeeded: Boolean) = whole.setNeedClientAuth(isNeeded)

    override fun getNeedClientAuth() = whole.needClientAuth

    override fun setWantClientAuth(isWanted: Boolean) = whole.setWantClientAuth(isWanted)

    override fun getWantClientAuth() = whole.wantClientAuth

    override fun setEnableSessionCreation(isAllowed: Boolean) = whole.setEnableSessionCreation(isAllowed)

    override fun getEnableSessionCreation() = whole.enableSessionCreation
}
