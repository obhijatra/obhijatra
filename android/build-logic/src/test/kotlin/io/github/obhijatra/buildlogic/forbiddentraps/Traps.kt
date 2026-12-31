// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic.forbiddentraps

import java.lang.invoke.MethodHandle
import java.lang.invoke.MethodHandles
import java.lang.invoke.MethodType
import java.lang.reflect.Method
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.Socket
import java.net.SocketTimeoutException
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.net.http.HttpClient
import java.nio.channels.SocketChannel
import javax.net.ssl.SSLException

// Seeded traps for the forbidden-API gate (ForbiddenApiTest). Each class below is compiled by build-logic's own
// Kotlin compiler and read back as bytes; none is ever called. One small class per case, so that every finding
// can be traced to the code that caused it. Top-level functions would all land in one class (TrapsKt), so
// there are none.

/** NET: opens a socket. */
class SocketTrap {
    fun open(): Socket = Socket("h", 1)
}

/** NET: reads a web address; Kotlin's readText compiles to a call that takes a java.net.URL. */
class UrlReadTextTrap {
    fun read(address: String): String = URI(address).toURL().readText()
}

/** NET: a socket subclass, refused through its superclass. */
class EvilSocket : Socket()

/** NET: a field of a refused type. */
class HttpFieldTrap {
    var connection: HttpURLConnection? = null
}

/** PROCESS: starts a process with ProcessBuilder. */
class ProcessBuilderTrap {
    fun start(): Process = ProcessBuilder("x").start()
}

/** PROCESS: starts a process with Runtime.exec. */
class RuntimeExecTrap {
    fun run(): Process = Runtime.getRuntime().exec(arrayOf("x"))
}

/** CODELOAD: loads a native library named by a constant (grantable for that library only). */
class LoadLibraryConstantTrap {
    fun load() {
        System.loadLibrary("sqlcipher")
    }
}

/** CODELOAD: loads a native library whose name is a parameter (never grantable). */
class LoadLibraryVariableTrap {
    fun load(name: String) {
        System.loadLibrary(name)
    }
}

/**
 * CODELOAD: loads one of two constant names, chosen at run time. The constant is not the instruction just before
 * the call, so the name is "not a constant" (critique 1.7).
 */
class LoadLibraryChoiceTrap {
    fun load(first: Boolean) {
        val library = if (first) "a" else "b"
        System.loadLibrary(library)
    }
}

/** REFLECT: finds a class by name. */
class ForNameTrap {
    fun find(): Class<*> = Class.forName("java.net.Socket")
}

/** REFLECT: calls a method found by reflection. */
class MethodInvokeTrap {
    fun call(method: Method): Any? = method.invoke(null)
}

/** NET: looks up a host name. */
class InetTrap {
    fun resolve(): InetAddress = InetAddress.getByName("h")
}

/** NET: opens a raw socket through java.nio. */
class SocketChannelTrap {
    fun open(): SocketChannel = SocketChannel.open()
}

/** NET: catches a TLS exception, which only network code throws. */
class SslCatchTrap {
    fun guard(block: () -> Unit): String? = try {
        block()
        null
    } catch (error: SSLException) {
        error.message
    }
}

/** NET: Java's own HTTP client (java.net.http). */
class HttpClientTrap {
    fun make(): HttpClient = HttpClient.newHttpClient()
}

/** CODELOAD (and REFLECT, as the owner of loadClass): a class loader of our own. */
class ClassLoaderSubclassTrap : ClassLoader()

/**
 * REFLECT and PROCESS: binds Runtime.exec by name through a method handle, with no call to exec in the bytecode
 * (critique 0.0). The class literal Process is the second line of defence.
 */
class LookupBindTrap {
    fun bind(): MethodHandle = MethodHandles.lookup()
        .bind(Runtime.getRuntime(), "exec", MethodType.methodType(Process::class.java, String::class.java))
}

/**
 * Must pass: URI and the URL text helpers, a java.net exception caught from a library, a lambda, a string
 * template, the class's own name and a resource read as a stream.
 */
class CleanControl {
    fun address(text: String): String {
        val uri = URI("https", "example.org", "/$text", null)
        val decoded = URLDecoder.decode(URLEncoder.encode(text, Charsets.UTF_8), Charsets.UTF_8)
        val twice: (String) -> String = { it + it }
        return "$uri $decoded ${twice(javaClass.name)}"
    }

    fun timedOut(block: () -> Unit): Boolean = try {
        block()
        false
    } catch (error: SocketTimeoutException) {
        true
    }

    fun hasResource(): Boolean = javaClass.getResourceAsStream("x")?.use { true } ?: false
}
