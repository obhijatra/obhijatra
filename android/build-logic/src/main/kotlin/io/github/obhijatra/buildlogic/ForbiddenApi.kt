// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import io.github.obhijatra.buildlogic.ApiRule.CODELOAD
import io.github.obhijatra.buildlogic.ApiRule.NET
import io.github.obhijatra.buildlogic.ApiRule.PROCESS
import io.github.obhijatra.buildlogic.ApiRule.REFLECT
import io.github.obhijatra.buildlogic.ApiRule.WEBVIEW
import org.objectweb.asm.ClassReader
import org.objectweb.asm.ClassVisitor
import org.objectweb.asm.ConstantDynamic
import org.objectweb.asm.FieldVisitor
import org.objectweb.asm.Handle
import org.objectweb.asm.Label
import org.objectweb.asm.MethodVisitor
import org.objectweb.asm.Opcodes
import org.objectweb.asm.Type

/**
 * The kinds of call that only named modules may make (IC-114, build plan 2.7): network calls, starting processes
 * and loading code, plus reflection (which would get round the other three by name) and web views.
 */
enum class ApiRule { NET, PROCESS, CODELOAD, REFLECT, WEBVIEW }

/**
 * One row of the forbidden-API table: what is refused, and under which rule.
 *
 * [type] is a pattern over JVM internal names (`java/net/Socket`): `**` matches any run of characters, packages
 * included, and `*` matches within one name. A pattern with no `*` also matches the type's nested classes, so
 * `android/app/DownloadManager` also refuses `android/app/DownloadManager$Request`.
 *
 * If [methods] is empty, the type itself is refused wherever it is referred to. Otherwise only calls to those
 * methods (and method handles on them) are refused. Each entry is a method-name pattern, optionally followed by a
 * descriptor pattern in which `*` matches anything: `parse(Ljava/lang/String;*` refuses `parse(String)` and
 * `parse(String, handler)` but not `parse(InputStream)`. A class that extends or implements the owner of a method
 * ban is refused as well (unless the owner is a pattern with `*`), because a call on that class would name the
 * class, not the owner.
 *
 * [except] lists type patterns that [type] does not cover. [named] is true for the APIs that build plan 2.7 names
 * (IC-114) and false for protections added on top of them.
 */
data class Ban(
    val rule: ApiRule,
    val type: String,
    val methods: List<String> = emptyList(),
    val except: List<String> = emptyList(),
    val named: Boolean
)

/**
 * One forbidden reference in one compiled class.
 *
 * [className] is the class's dotted name. [source] is "GateTrapNetwork.kt:13", or just the file name when the
 * reference has no line (a field's type, say), or "?" when the class does not say which file it came from.
 * [reference] is the dotted type, followed by ".method" for a method ban. [detail] says more about a native
 * library load ("loadLibrary:sqlcipher", "loadLibrary:(not a constant)", "load:(path)"), or is "subclass" when the
 * class extends or implements a refused owner.
 */
data class Finding(
    val rule: ApiRule,
    val className: String,
    val source: String,
    val reference: String,
    val detail: String? = null
) {
    /**
     * The line used in reports and failure messages, for example
     * "[NET] io.github.obhijatra.app.GateTrapNetwork (GateTrapNetwork.kt:13) uses java.net.HttpURLConnection".
     */
    fun line(): String = "[$rule] $className ($source) uses $reference" + (detail?.let { " ($it)" } ?: "")
}

/**
 * Thrown when a class file cannot be read (for example one newer than the class reader understands). The gate
 * treats it as a coverage gap, never as a pass.
 */
class UnreadableClassException(message: String, cause: Throwable?) : Exception(message, cause)

/**
 * The forbidden-API gate's rules and class-file scanner (IC-114, build plan 2.7). It reads our own compiled classes
 * with ASM and lists every reference to a refused API; [ungranted] then removes what a module's grants allow.
 *
 * What is read: the superclass and interfaces; field types; method parameter, return and `throws` types; and, in
 * method code, every type, field, method call, `invokedynamic`, constant (class literals, method types, method
 * handles and dynamic constants, followed all the way down), multi-dimensional array and caught exception type.
 * What is not read: generic signatures, annotations and local-variable names, which cannot call anything.
 */
object ForbiddenApi {
    const val CODE = "OBHIJATRA_FORBIDDEN_API"

    /** Every socket call of android.system.Os (all public API in the android-37.2 SDK). */
    private val OS_SOCKET_CALLS = listOf(
        "accept",
        "bind",
        "connect",
        "getpeername",
        "getsockname",
        "getsockoptTimeval",
        "listen",
        "recvfrom",
        "recvmsg",
        "sendmsg",
        "sendto",
        "setsockoptInt",
        "setsockoptTimeval",
        "shutdown",
        "socket",
        "socketpair"
    )

    /** Matches a URI given as a String as the first argument: the parser would fetch it. */
    private const val FROM_ADDRESS = "(Ljava/lang/String;*"

    /** The rule table (design section 4.2, as changed by the step 2c spec). */
    val BANS: List<Ban> = listOf(
        // NET, named by build plan 2.7.
        Ban(NET, "java/net/Socket", named = true),
        Ban(NET, "java/net/ServerSocket", named = true),
        Ban(NET, "java/net/DatagramSocket", named = true),
        Ban(NET, "java/net/HttpURLConnection", named = true),
        Ban(NET, "java/net/URL", methods = listOf("openConnection"), named = true),
        Ban(NET, "javax/net/**", named = true),
        Ban(NET, "okhttp3/**", named = true),
        Ban(NET, "android/net/LocalSocket", named = true),
        // NET, added: every other java.net type (URL in any use, URLConnection, InetAddress and other name look-ups,
        // MulticastSocket, URLClassLoader, Proxy, CookieHandler, Authenticator, java.net.http), except the text
        // helpers and java.net's own exceptions, which a library may throw at us.
        Ban(
            NET,
            "java/net/**",
            except = listOf(
                "java/net/URI",
                "java/net/URLEncoder",
                "java/net/URLDecoder",
                "java/net/IDN",
                "java/net/*Exception"
            ),
            named = false
        ),
        // NET, added: raw sockets through java.nio.
        Ban(NET, "java/nio/channels/SocketChannel", named = false),
        Ban(NET, "java/nio/channels/ServerSocketChannel", named = false),
        Ban(NET, "java/nio/channels/DatagramChannel", named = false),
        Ban(NET, "java/nio/channels/AsynchronousSocketChannel", named = false),
        Ban(NET, "java/nio/channels/AsynchronousServerSocketChannel", named = false),
        Ban(NET, "java/nio/channels/NetworkChannel", named = false),
        // NET, added: Android's own sockets, name look-ups, VPN, HTTP stack (HttpEngine) and service discovery.
        Ban(NET, "android/net/LocalServerSocket", named = false),
        Ban(NET, "android/net/LocalSocketAddress", named = false),
        Ban(NET, "android/net/DnsResolver", named = false),
        Ban(NET, "android/net/SSLCertificateSocketFactory", named = false),
        Ban(NET, "android/net/VpnService", named = false),
        Ban(NET, "android/net/http/**", named = false),
        Ban(NET, "android/net/nsd/**", named = false),
        // NET, added: a Network may be passed around (a connectivity check), but not used to connect or look up.
        Ban(
            NET,
            "android/net/Network",
            methods = listOf("openConnection", "bindSocket", "getSocketFactory", "getByName", "getAllByName"),
            named = false
        ),
        // NET, added: sockets through android.system.Os.
        Ban(NET, "android/system/Os", methods = OS_SOCKET_CALLS, named = false),
        Ban(NET, "android/system/UnixSocketAddress", named = false),
        // NET, added: the system downloads on our behalf.
        Ban(NET, "android/app/DownloadManager", named = false),
        // NET, added: HTTP and network libraries.
        Ban(NET, "com/squareup/okhttp/**", named = false),
        Ban(NET, "retrofit2/**", named = false),
        Ban(NET, "io/ktor/**", named = false),
        Ban(NET, "com/android/volley/**", named = false),
        Ban(NET, "org/chromium/net/**", named = false),
        Ban(NET, "org/apache/http/**", named = false),
        Ban(NET, "org/apache/hc/**", named = false),
        Ban(NET, "io/netty/**", named = false),
        // NET, added (critique 0.7): a logging handler that opens a TCP connection, and XML read from an address.
        Ban(NET, "java/util/logging/SocketHandler", named = false),
        Ban(NET, "javax/xml/parsers/DocumentBuilder", methods = listOf("parse$FROM_ADDRESS"), named = false),
        Ban(NET, "javax/xml/parsers/SAXParser", methods = listOf("parse$FROM_ADDRESS"), named = false),
        Ban(NET, "org/xml/sax/XMLReader", methods = listOf("parse$FROM_ADDRESS"), named = false),
        Ban(NET, "org/xml/sax/InputSource", methods = listOf("<init>$FROM_ADDRESS", "setSystemId"), named = false),
        Ban(
            NET,
            "javax/xml/transform/stream/StreamSource",
            methods = listOf("<init>$FROM_ADDRESS", "setSystemId"),
            named = false
        ),
        // PROCESS, named by build plan 2.7.
        Ban(PROCESS, "java/lang/Runtime", methods = listOf("exec"), named = true),
        Ban(PROCESS, "java/lang/ProcessBuilder", named = true),
        // PROCESS, added: Os.execv and Os.execve are public SDK API; Process is refused as a second line of defence.
        Ban(PROCESS, "android/system/Os", methods = listOf("execv", "execve"), named = false),
        Ban(PROCESS, "java/lang/Process", named = false),
        // CODELOAD, named by build plan 2.7. A loadLibrary call can be granted per library name; see ungranted.
        Ban(CODELOAD, "dalvik/system/*ClassLoader", named = true),
        Ban(CODELOAD, "java/lang/System", methods = listOf("load", "loadLibrary"), named = true),
        // CODELOAD, added. A class whose superclass is java/lang/ClassLoader is refused by the scanner itself.
        Ban(CODELOAD, "java/lang/Runtime", methods = listOf("load", "loadLibrary"), named = false),
        Ban(CODELOAD, "dalvik/system/DexFile", named = false),
        Ban(CODELOAD, "java/security/SecureClassLoader", named = false),
        Ban(CODELOAD, "java/net/URLClassLoader", named = false),
        Ban(
            CODELOAD,
            "java/lang/invoke/MethodHandles\$Lookup",
            methods = listOf("defineClass", "defineHiddenClass*"),
            named = false
        ),
        // CODELOAD, added (critique 0.6): running another app's code. These names are refused on any owner, because
        // a call made inside an Activity (or an Instrumentation subclass) names our own class as the owner.
        Ban(CODELOAD, "**", methods = listOf("createPackageContext", "createContextForSplit"), named = false),
        Ban(CODELOAD, "**", methods = listOf("newActivity", "newApplication"), named = false),
        Ban(CODELOAD, "android/os/Debug", methods = listOf("attachJvmtiAgent"), named = false),
        Ban(CODELOAD, "android/app/NativeActivity", named = false),
        // REFLECT, added: without these, every rule above could be reached by name.
        Ban(REFLECT, "java/lang/Class", methods = listOf("forName", "newInstance"), named = false),
        Ban(REFLECT, "java/lang/ClassLoader", methods = listOf("loadClass"), named = false),
        Ban(REFLECT, "java/lang/reflect/Method", methods = listOf("invoke"), named = false),
        Ban(REFLECT, "java/lang/reflect/Constructor", methods = listOf("newInstance"), named = false),
        Ban(
            REFLECT,
            "java/lang/invoke/MethodHandles\$Lookup",
            methods = listOf("find*", "unreflect*", "bind"),
            named = false
        ),
        Ban(
            REFLECT,
            "kotlin/reflect/**",
            methods = listOf("call", "callBy", "callSuspend", "callSuspendBy"),
            named = false
        ),
        // WEBVIEW: android.webkit is named by build plan 2.7; AndroidX's WebView library is added.
        Ban(WEBVIEW, "android/webkit/**", named = true),
        Ban(WEBVIEW, "androidx/webkit/**", named = false)
    )

    private val matchers = BANS.map(::Matcher)

    /** Findings in one class file; throws UnreadableClassException for bytes ASM cannot read. */
    fun scan(bytes: ByteArray): List<Finding> = reading(bytes) { reader ->
        val scanner = Scanner(matchers)
        reader.accept(scanner, ClassReader.SKIP_FRAMES)
        scanner.findings()
    }

    /** The class's dotted name, for the report's class list (same exception rule). */
    fun className(bytes: ByteArray): String = reading(bytes) { reader -> dotted(reader.className) }

    /**
     * Findings no grant allows, given this module's grants (see Grant). Never-grantable details are never allowed.
     *
     * A grant must have the finding's rule. A `loadLibrary:<name>` finding needs a grant whose detail is exactly
     * that text. A grant without a detail covers every other finding of its rule. `loadLibrary:(not a constant)` and
     * `load:(path)` are never allowed. Grants are not checked for their module here: each task receives only its
     * own module's grants.
     */
    fun ungranted(findings: List<Finding>, grants: List<Grant>): List<Finding> =
        findings.filter { finding -> grants.none { allows(it, finding) } }

    private fun allows(grant: Grant, finding: Finding): Boolean {
        val detail = finding.detail
        return when {
            grant.rule != finding.rule -> false

            detail == NOT_A_CONSTANT || detail == LOAD_PATH -> false

            detail != null && detail.startsWith(LOAD_LIBRARY) ->
                grant.detail == detail && ForbiddenApiGrants.LIBRARY_DETAIL.matches(detail)

            else -> grant.detail == null
        }
    }

    /**
     * Runs [block] on a reader for [bytes]. Anything ASM (or the scan) cannot cope with becomes an
     * UnreadableClassException, so a strange class file can only fail the gate, never pass it.
     */
    private fun <T> reading(bytes: ByteArray, block: (ClassReader) -> T): T {
        if (bytes.size < CLASS_MAGIC.size || CLASS_MAGIC.indices.any { bytes[it] != CLASS_MAGIC[it] }) {
            throw UnreadableClassException("not a class file: it does not start with 0xCAFEBABE", null)
        }
        try {
            return block(ClassReader(bytes))
        } catch (error: RuntimeException) {
            throw UnreadableClassException(
                "cannot read the class file: ${error.message ?: error.javaClass.name}",
                error
            )
        } catch (error: StackOverflowError) {
            throw UnreadableClassException("cannot read the class file: its constants nest too deeply", error)
        }
    }
}

/** The first four bytes of every class file. */
private val CLASS_MAGIC = byteArrayOf(0xCA.toByte(), 0xFE.toByte(), 0xBA.toByte(), 0xBE.toByte())

/** The text every native-library finding's detail starts with, followed by the library name. */
private const val LOAD_LIBRARY = "loadLibrary:"

/** A finding's detail for a loadLibrary call whose library name is not a constant: never grantable. */
private const val NOT_A_CONSTANT = "loadLibrary:(not a constant)"

/** A finding's detail for System.load and Runtime.load, which take a path: never grantable. */
private const val LOAD_PATH = "load:(path)"

/** The detail of a finding for a class that extends or implements the owner of a refused API. */
private const val SUBCLASS = "subclass"

/** java/lang/ClassLoader: a class that extends it directly is refused under CODELOAD (it can define classes). */
private const val CLASS_LOADER = "java/lang/ClassLoader"

/** The owners whose `load` and `loadLibrary` calls get a detail naming the library. */
private val LIBRARY_LOADERS = setOf("java/lang/System", "java/lang/Runtime")

/** A ban with its patterns turned into regular expressions once. */
private class Matcher(val ban: Ban) {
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
     * True if a class that extends or implements [supertype] is refused: [supertype] is the owner of this method
     * ban, named without a pattern. Calls on such a class would name the class, not the owner, and so get round
     * the method ban.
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

/** An internal name in dotted form, with control characters escaped so that no name can break a report line. */
private fun dotted(internalName: String): String = printable(internalName.replace('/', '.'))

private fun printable(text: String): String = buildString {
    for (character in text) {
        if (character.isISOControl()) append("\\u%04x".format(character.code)) else append(character)
    }
}

/** The class and interface names inside a type: an array is reduced to its element; primitives give none. */
private fun objectNames(type: Type): List<String> = when (type.sort) {
    Type.METHOD -> (type.argumentTypes.toList() + type.returnType).flatMap(::objectNames)
    Type.ARRAY -> objectNames(type.elementType)
    Type.OBJECT -> listOf(type.internalName)
    else -> emptyList()
}

/**
 * Reads one class for ForbiddenApi.scan. Findings are kept in the order they are met, once per (rule, reference,
 * detail), with the first place they were met. The source file is only known after `visit`, so lines are kept
 * and turned into [Finding.source] at the end.
 */
private class Scanner(private val matchers: List<Matcher>) : ClassVisitor(Opcodes.ASM9) {
    private data class Key(val rule: ApiRule, val reference: String, val detail: String?)

    private var className = "?"
    private var sourceFile: String? = null
    private val found = LinkedHashMap<Key, Int?>()

    fun findings(): List<Finding> = found.map { (key, line) ->
        Finding(key.rule, dotted(className), source(line), key.reference, key.detail)
    }

    private fun source(line: Int?): String {
        val file = sourceFile?.let(::printable) ?: return "?"
        return if (line == null) file else "$file:$line"
    }

    override fun visit(
        version: Int,
        access: Int,
        name: String,
        signature: String?,
        superName: String?,
        interfaces: Array<out String>?
    ) {
        className = name
        superName?.let(::checkSupertype)
        interfaces?.forEach(::checkSupertype)
    }

    override fun visitSource(source: String?, debug: String?) {
        sourceFile = source
    }

    override fun visitField(
        access: Int,
        name: String,
        descriptor: String,
        signature: String?,
        value: Any?
    ): FieldVisitor? {
        checkDescriptor(descriptor, null)
        return null
    }

    override fun visitMethod(
        access: Int,
        name: String,
        descriptor: String,
        signature: String?,
        exceptions: Array<out String>?
    ): MethodVisitor {
        checkDescriptor(descriptor, null)
        exceptions?.forEach { checkType(it, null) }
        return Code()
    }

    private fun add(rule: ApiRule, reference: String, detail: String?, line: Int?) {
        val key = Key(rule, reference, detail)
        if (key !in found) found[key] = line
    }

    /** A superclass or interface: refused as a type, and as the owner of a method ban (see Matcher). */
    private fun checkSupertype(name: String) {
        checkType(name, null)
        if (name == CLASS_LOADER) add(CODELOAD, dotted(name), SUBCLASS, null)
        matchers.filter { it.refusesSubclass(name) }.forEach { add(it.ban.rule, dotted(name), SUBCLASS, null) }
    }

    /** An internal name, or an array descriptor (`[Ljava/net/Socket;`), as some instructions give. */
    private fun checkType(name: String, line: Int?) {
        for (target in objectNames(Type.getObjectType(name))) {
            matchers.filter { it.refusesType(target) }.forEach { add(it.ban.rule, dotted(target), null, line) }
        }
    }

    /** A field or method descriptor: every class it names. */
    private fun checkDescriptor(descriptor: String, line: Int?) {
        objectNames(Type.getType(descriptor)).forEach { checkType(it, line) }
    }

    /**
     * A call to [owner].[name], or a method handle on it. [pushed] is the String constant loaded by the instruction
     * just before the call, if there was one: only then does a loadLibrary finding name its library.
     */
    private fun checkCall(owner: String, name: String, descriptor: String, pushed: String?, line: Int?) {
        val target = objectNames(Type.getObjectType(owner)).singleOrNull() ?: return
        val detail = when {
            target !in LIBRARY_LOADERS -> null
            name == "loadLibrary" -> pushed?.let { LOAD_LIBRARY + printable(it) } ?: NOT_A_CONSTANT
            name == "load" -> LOAD_PATH
            else -> null
        }
        matchers.filter { it.refusesCall(target, name, descriptor) }
            .forEach { add(it.ban.rule, "${dotted(target)}.$name", detail, line) }
    }

    /** A method handle: its owner, the method it points at (field handles point at no method) and its descriptor. */
    private fun checkHandle(handle: Handle, line: Int?) {
        checkType(handle.owner, line)
        if (handle.tag >= Opcodes.H_INVOKEVIRTUAL) checkCall(handle.owner, handle.name, handle.desc, null, line)
        checkDescriptor(handle.desc, line)
    }

    /** A constant: a class literal or method type, a method handle, or a dynamic constant (read all the way down). */
    private fun checkConstant(value: Any?, line: Int?) {
        when (value) {
            is Type -> objectNames(value).forEach { checkType(it, line) }

            is Handle -> checkHandle(value, line)

            is ConstantDynamic -> {
                checkDescriptor(value.descriptor, line)
                checkHandle(value.bootstrapMethod, line)
                for (index in 0 until value.bootstrapMethodArgumentCount) {
                    checkConstant(value.getBootstrapMethodArgument(index), line)
                }
            }
        }
    }

    /**
     * One method's code. [pushed] holds a String constant only while the last instruction seen was the LDC that
     * loaded it: every other instruction, and every label (a jump may land there), clears it (critique 1.7).
     */
    private inner class Code : MethodVisitor(Opcodes.ASM9) {
        private var line: Int? = null
        private var pushed: String? = null

        override fun visitLineNumber(line: Int, start: Label) {
            this.line = line
        }

        override fun visitLabel(label: Label) {
            pushed = null
        }

        override fun visitInsn(opcode: Int) {
            pushed = null
        }

        override fun visitIntInsn(opcode: Int, operand: Int) {
            pushed = null
        }

        override fun visitVarInsn(opcode: Int, varIndex: Int) {
            pushed = null
        }

        override fun visitTypeInsn(opcode: Int, type: String) {
            pushed = null
            checkType(type, line)
        }

        override fun visitFieldInsn(opcode: Int, owner: String, name: String, descriptor: String) {
            pushed = null
            checkType(owner, line)
            checkDescriptor(descriptor, line)
        }

        override fun visitMethodInsn(
            opcode: Int,
            owner: String,
            name: String,
            descriptor: String,
            isInterface: Boolean
        ) {
            val constant = pushed
            pushed = null
            checkType(owner, line)
            checkCall(owner, name, descriptor, constant, line)
            checkDescriptor(descriptor, line)
        }

        override fun visitInvokeDynamicInsn(
            name: String,
            descriptor: String,
            bootstrapMethodHandle: Handle,
            vararg bootstrapMethodArguments: Any?
        ) {
            pushed = null
            checkDescriptor(descriptor, line)
            checkHandle(bootstrapMethodHandle, line)
            bootstrapMethodArguments.forEach { checkConstant(it, line) }
        }

        override fun visitJumpInsn(opcode: Int, label: Label) {
            pushed = null
        }

        override fun visitLdcInsn(value: Any?) {
            pushed = value as? String
            checkConstant(value, line)
        }

        override fun visitIincInsn(varIndex: Int, increment: Int) {
            pushed = null
        }

        override fun visitTableSwitchInsn(min: Int, max: Int, dflt: Label, vararg labels: Label) {
            pushed = null
        }

        override fun visitLookupSwitchInsn(dflt: Label, keys: IntArray, labels: Array<out Label>) {
            pushed = null
        }

        override fun visitMultiANewArrayInsn(descriptor: String, numDimensions: Int) {
            pushed = null
            checkType(descriptor, line)
        }

        override fun visitTryCatchBlock(start: Label, end: Label, handler: Label, type: String?) {
            type?.let { checkType(it, line) }
        }
    }
}
