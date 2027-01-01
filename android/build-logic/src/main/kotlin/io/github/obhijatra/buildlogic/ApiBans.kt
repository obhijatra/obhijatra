// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import io.github.obhijatra.buildlogic.ApiRule.CODELOAD
import io.github.obhijatra.buildlogic.ApiRule.NET
import io.github.obhijatra.buildlogic.ApiRule.PROCESS
import io.github.obhijatra.buildlogic.ApiRule.REFLECT
import io.github.obhijatra.buildlogic.ApiRule.WEBVIEW

/**
 * What our own code may do only where ForbiddenApiGrants says so: speak to a network, start programs, load code, call
 * by reflection (which would get round the others by name) and show web pages.
 */
enum class ApiRule { NET, PROCESS, CODELOAD, REFLECT, WEBVIEW }

/**
 * One row of the table of refused APIs.
 *
 * [type] is a pattern over names as compiled classes write them (`java/net/Socket`): `**` matches any run of
 * characters, packages included, and `*` matches within one name. A pattern with no `*` also matches the type's
 * nested classes, so `android/app/DownloadManager` also refuses `android/app/DownloadManager$Request`.
 *
 * If [methods] is empty, the type itself is refused wherever it is named. Otherwise only calls to those methods, and
 * references to them, are refused. Each is a pattern for the method's name, if need be followed by one for its
 * descriptor, in which `*` matches anything: `parse(Ljava/lang/String;*` refuses `parse(String)` and
 * `parse(String, handler)` but not `parse(InputStream)`. A class of ours that extends or implements the owner of
 * refused methods is refused as well (unless the owner is a pattern with `*`), because a call on that class would name
 * the class, not the owner.
 *
 * [except] lists type patterns that [type] does not cover.
 */
data class Ban(
    val rule: ApiRule,
    val type: String,
    val methods: List<String> = emptyList(),
    val except: List<String> = emptyList()
)

internal object ApiBans {
    /** Every call of android.system.Os that has to do with sockets. */
    private val osSocketCalls = arrayOf(
        "accept", "bind", "connect", "getpeername", "getsockname", "getsockoptTimeval", "listen", "recvfrom",
        "recvmsg", "sendmsg", "sendto", "setsockoptInt", "setsockoptTimeval", "shutdown", "socket", "socketpair"
    )

    /** An address given as a text, as the first argument: an XML parser or a player would fetch what is there. */
    private const val FROM_ADDRESS = "(Ljava/lang/String;*"

    /** The same with an Android Uri, after the context. */
    private const val FROM_URI = "(Landroid/content/Context;Landroid/net/Uri;*"

    /** What reads XML in Java and Android. All are named: a call names one of these, not the interface behind it. */
    private val xmlReaders = listOf(
        "org/xml/sax/XMLReader",
        "org/xml/sax/XMLFilter",
        "org/xml/sax/Parser",
        "org/xml/sax/helpers/XMLFilterImpl",
        "org/xml/sax/helpers/ParserAdapter",
        "org/xml/sax/helpers/XMLReaderAdapter",
        "org/xmlpull/v1/sax2/Driver"
    )

    private const val LOOKUP = "java/lang/invoke/MethodHandles\$Lookup"

    val ALL: List<Ban> = listOf(
        // All of java.net (sockets, URL in any use, look-ups of names, java.net.http and so on), except what only
        // handles text, and its exceptions, which a library may throw at us.
        Ban(
            NET,
            "java/net/**",
            except = listOf(
                "java/net/URI",
                "java/net/URLEncoder",
                "java/net/URLDecoder",
                "java/net/IDN",
                "java/net/*Exception"
            )
        ),
        // Also by itself, so that who may hold an address may not look one up: the question goes out of the phone.
        calls(
            NET,
            "java/net/Inet*Address",
            "getByName",
            "getAllByName",
            "getLocalHost",
            "getHostName",
            "getCanonicalHostName",
            "isReachable"
        ),
        types(NET, "javax/net/**"),
        types(NET, "java/nio/channels/SocketChannel"),
        types(NET, "java/nio/channels/ServerSocketChannel"),
        types(NET, "java/nio/channels/DatagramChannel"),
        types(NET, "java/nio/channels/AsynchronousSocketChannel"),
        types(NET, "java/nio/channels/AsynchronousServerSocketChannel"),
        types(NET, "java/nio/channels/NetworkChannel"),
        // All of android.net (Android's own sockets, look-ups of names, VPN, HTTP, search for services and so on), except
        // addresses as text and what tells which network the phone is on.
        Ban(
            NET,
            "android/net/**",
            except = listOf(
                "android/net/Uri",
                "android/net/ConnectivityManager",
                "android/net/Network",
                "android/net/NetworkCapabilities",
                "android/net/NetworkRequest",
                "android/net/LinkProperties",
                "android/net/RouteInfo"
            )
        ),
        calls(NET, "android/system/Os", *osSocketCalls),
        types(NET, "android/system/UnixSocketAddress"),
        // A Network may be passed around, to see which one the phone is on, but not used to connect or look up.
        calls(
            NET,
            "android/net/Network",
            "openConnection",
            "bindSocket",
            "getSocketFactory",
            "getByName",
            "getAllByName"
        ),
        // Parts of the phone that go to the internet for an app, often to the maker of the phone or to Google: with a
        // download, with coordinates to find the address of, and with what somebody says.
        types(NET, "android/app/DownloadManager"),
        types(NET, "android/location/Geocoder"),
        types(NET, "android/speech/SpeechRecognizer"),
        // Players of sound and film also take a web address. An open file or a MediaDataSource is allowed.
        calls(
            NET,
            "android/media/MediaPlayer",
            "setDataSource$FROM_ADDRESS",
            "setDataSource$FROM_URI",
            "create$FROM_URI",
            "addTimedTextSource$FROM_ADDRESS",
            "addTimedTextSource$FROM_URI"
        ),
        calls(
            NET,
            "android/media/MediaMetadataRetriever",
            "setDataSource$FROM_ADDRESS",
            "setDataSource$FROM_URI"
        ),
        calls(NET, "android/media/MediaExtractor", "setDataSource$FROM_ADDRESS", "setDataSource$FROM_URI"),
        types(NET, "android/media/AsyncPlayer"),
        types(NET, "android/widget/VideoView"),
        // Libraries.
        types(NET, "okhttp3/**"),
        types(NET, "com/squareup/okhttp/**"),
        types(NET, "retrofit2/**"),
        types(NET, "io/ktor/**"),
        types(NET, "com/android/volley/**"),
        types(NET, "org/chromium/net/**"),
        types(NET, "org/apache/http/**"),
        types(NET, "org/apache/hc/**"),
        types(NET, "io/netty/**"),
        // A log that goes to a server, and XML that is read from an address.
        types(NET, "java/util/logging/SocketHandler"),
        calls(NET, "javax/xml/parsers/DocumentBuilder", "parse$FROM_ADDRESS"),
        calls(NET, "javax/xml/parsers/SAXParser", "parse$FROM_ADDRESS"),
        *xmlReaders.map { calls(NET, it, "parse$FROM_ADDRESS") }.toTypedArray(),
        calls(NET, "org/xml/sax/InputSource", "<init>$FROM_ADDRESS", "setSystemId"),
        calls(NET, "javax/xml/transform/stream/StreamSource", "<init>$FROM_ADDRESS", "setSystemId"),

        calls(PROCESS, "java/lang/Runtime", "exec"),
        types(PROCESS, "java/lang/ProcessBuilder"),
        types(PROCESS, "java/lang/Process"),
        calls(PROCESS, "android/system/Os", "execv", "execve"),

        // A native library is granted by its name (see Finding).
        calls(CODELOAD, "java/lang/System", "load", "loadLibrary"),
        calls(CODELOAD, "java/lang/Runtime", "load", "loadLibrary"),
        types(CODELOAD, "dalvik/system/*ClassLoader"),
        types(CODELOAD, "dalvik/system/DexFile"),
        // And with it every class loader of our own, which could turn any bytes into a class.
        calls(CODELOAD, "java/lang/ClassLoader", "defineClass"),
        types(CODELOAD, "java/security/SecureClassLoader"),
        types(CODELOAD, "java/net/URLClassLoader"),
        calls(CODELOAD, LOOKUP, "defineClass", "defineHiddenClass*"),
        calls(CODELOAD, "android/os/Debug", "attachJvmtiAgent"),
        types(CODELOAD, "android/app/NativeActivity"),
        types(CODELOAD, "android/app/Instrumentation"),
        // Another app's code. Refused on any owner, because a call made inside an activity names our own class.
        calls(CODELOAD, "**", "createPackageContext", "createContextForSplit"),

        calls(REFLECT, "java/lang/Class", "forName", "newInstance"),
        calls(REFLECT, "java/lang/ClassLoader", "loadClass"),
        calls(REFLECT, "java/lang/reflect/Method", "invoke"),
        calls(REFLECT, "java/lang/reflect/Constructor", "newInstance"),
        calls(REFLECT, LOOKUP, "find*", "unreflect*", "bind"),
        calls(REFLECT, "kotlin/reflect/**", "call", "callBy", "callSuspend", "callSuspendBy"),

        // MimeTypeMap only lives beside the web view: it is a list of endings of file names.
        Ban(WEBVIEW, "android/webkit/**", except = listOf("android/webkit/MimeTypeMap")),
        types(WEBVIEW, "androidx/webkit/**")
    )

    private fun types(rule: ApiRule, type: String) = Ban(rule, type)

    private fun calls(rule: ApiRule, owner: String, vararg methods: String) = Ban(rule, owner, methods.toList())
}

/** A ban with its patterns turned into regular expressions once. */
internal class Matcher(val ban: Ban) {
    private val type = typeRegex(ban.type)
    private val except = ban.except.map(::typeRegex)
    private val methods = ban.methods.map(::methodRegexes)

    /** True if [name] (an internal name) is a type this ban refuses wherever it is referred to. */
    fun refusesType(name: String): Boolean = methods.isEmpty() && covers(name)

    /** True if a call to (or a method handle on) [owner].[name] with [descriptor] is refused. */
    fun refusesCall(owner: String, name: String, descriptor: String): Boolean =
        methods.any { (method, arguments) -> method.matches(name) && arguments?.matches(descriptor) != false } &&
            covers(owner)

    /**
     * True if a class that extends or implements [supertype] is refused: calls on such a class would name the class
     * and not the owner of this method ban, and so get round it.
     */
    fun refusesSubclass(supertype: String): Boolean = methods.isNotEmpty() && '*' !in ban.type && covers(supertype)

    private fun covers(name: String): Boolean = type.matches(name) && except.none { it.matches(name) }
}

/** A type pattern as a regular expression; a pattern with no `*` also matches nested classes (`X$Y`). */
private fun typeRegex(pattern: String): Regex {
    val body = globToRegex(pattern, star = "[^/]*")
    return Regex(if ('*' in pattern) body else "$body(\\$[^/]*)?")
}

/** A method pattern as a name expression and, if it has a `(`, a descriptor expression. */
private fun methodRegexes(pattern: String): Pair<Regex, Regex?> {
    val open = pattern.indexOf('(')
    if (open < 0) return Regex(globToRegex(pattern, star = "[^/]*")) to null
    return Regex(globToRegex(pattern.substring(0, open), star = "[^/]*")) to
        Regex(globToRegex(pattern.substring(open), star = ".*"))
}

/** A pattern as a regular expression: `**` matches anything, `*` matches [star], and the rest is literal. */
private fun globToRegex(pattern: String, star: String): String = Regex("""\*\*|\*|[^*]+""").findAll(pattern)
    .joinToString("") {
        when (it.value) {
            "**" -> ".*"
            "*" -> star
            else -> Regex.escape(it.value)
        }
    }
