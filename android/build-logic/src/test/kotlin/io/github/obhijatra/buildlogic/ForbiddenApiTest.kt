// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import io.github.obhijatra.buildlogic.ApiRule.CODELOAD
import io.github.obhijatra.buildlogic.ApiRule.NET
import io.github.obhijatra.buildlogic.ApiRule.PROCESS
import io.github.obhijatra.buildlogic.ApiRule.REFLECT
import io.github.obhijatra.buildlogic.ApiRule.WEBVIEW
import java.lang.reflect.Modifier
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import org.objectweb.asm.ClassWriter
import org.objectweb.asm.ConstantDynamic
import org.objectweb.asm.Handle
import org.objectweb.asm.Label
import org.objectweb.asm.MethodVisitor
import org.objectweb.asm.Opcodes
import org.objectweb.asm.Type

/**
 * Seeded traps for the forbidden-API gate (IC-114, build plan 2.7; Wave 1 step 2c). Real compiler output comes from
 * forbiddentraps/Traps.kt; every other class here is made byte by byte with ASM. None is ever loaded or run.
 */
class ForbiddenApiTest {
    // ---- Real compiler output

    @Test
    fun realCompilerOutputIsRefusedClassByClass() {
        val expected = mapOf(
            "SocketTrap" to setOf("NET java.net.Socket"),
            "UrlReadTextTrap" to setOf("NET java.net.URL"),
            "EvilSocket" to setOf("NET java.net.Socket"),
            "HttpFieldTrap" to setOf("NET java.net.HttpURLConnection"),
            "ProcessBuilderTrap" to setOf("PROCESS java.lang.ProcessBuilder", "PROCESS java.lang.Process"),
            "RuntimeExecTrap" to setOf("PROCESS java.lang.Runtime.exec", "PROCESS java.lang.Process"),
            "LoadLibraryConstantTrap" to setOf("CODELOAD java.lang.System.loadLibrary (loadLibrary:sqlcipher)"),
            "LoadLibraryVariableTrap" to setOf("CODELOAD java.lang.System.loadLibrary ($NOT_A_CONSTANT)"),
            "LoadLibraryChoiceTrap" to setOf("CODELOAD java.lang.System.loadLibrary ($NOT_A_CONSTANT)"),
            "ForNameTrap" to setOf("REFLECT java.lang.Class.forName"),
            "MethodInvokeTrap" to setOf("REFLECT java.lang.reflect.Method.invoke"),
            "InetTrap" to setOf("NET java.net.InetAddress"),
            "SocketChannelTrap" to setOf("NET java.nio.channels.SocketChannel"),
            "SslCatchTrap" to setOf("NET javax.net.ssl.SSLException"),
            "HttpClientTrap" to setOf("NET java.net.http.HttpClient"),
            "ClassLoaderSubclassTrap" to setOf(
                "CODELOAD java.lang.ClassLoader (subclass)",
                "REFLECT java.lang.ClassLoader (subclass)"
            ),
            "LookupBindTrap" to setOf("REFLECT $LOOKUP_DOTTED.bind", "PROCESS java.lang.Process")
        )
        for ((name, keys) in expected) {
            val findings = ForbiddenApi.scan(trap(name))
            assertEquals(name, keys, findings.map(::key).toSet())
            for (finding in findings) {
                assertEquals("$TRAPS.$name", finding.className)
                assertTrue(finding.line(), finding.source == "Traps.kt" || finding.source.startsWith("Traps.kt:"))
            }
        }
    }

    @Test
    fun cleanControlHasNoFindings() {
        assertClean(trap("CleanControl"))
        assertEquals("$TRAPS.CleanControl", ForbiddenApi.className(trap("CleanControl")))
    }

    // ---- The rule table, on made-up classes

    @Test
    fun everyNamedApiIsRefused() {
        assertRefused(NET, "java.net.Socket", uses("java/net/Socket"))
        assertRefused(NET, "java.net.ServerSocket", uses("java/net/ServerSocket"))
        assertRefused(NET, "java.net.DatagramSocket", uses("java/net/DatagramSocket"))
        assertRefused(NET, "java.net.HttpURLConnection", uses("java/net/HttpURLConnection"))
        assertRefused(
            NET,
            "java.net.URL.openConnection",
            calls("java/net/URL", "openConnection", "()Ljava/net/URLConnection;")
        )
        assertRefused(NET, "javax.net.ssl.SSLSocketFactory", uses("javax/net/ssl/SSLSocketFactory"))
        assertRefused(NET, "okhttp3.OkHttpClient", uses("okhttp3/OkHttpClient"))
        assertRefused(NET, "android.net.LocalSocket", uses("android/net/LocalSocket"))
        assertRefused(
            PROCESS,
            "java.lang.Runtime.exec",
            calls("java/lang/Runtime", "exec", "([Ljava/lang/String;)Ljava/lang/Process;")
        )
        assertRefused(PROCESS, "java.lang.ProcessBuilder", uses("java/lang/ProcessBuilder"))
        assertRefused(CODELOAD, "dalvik.system.DexClassLoader", uses("dalvik/system/DexClassLoader"))
        assertRefused(CODELOAD, "dalvik.system.PathClassLoader", uses("dalvik/system/PathClassLoader"))
        assertRefused(
            CODELOAD,
            "java.lang.System.loadLibrary",
            calls("java/lang/System", "loadLibrary", STRING_TO_VOID, Opcodes.INVOKESTATIC)
        )
        assertRefused(
            CODELOAD,
            "java.lang.System.load",
            calls("java/lang/System", "load", STRING_TO_VOID, Opcodes.INVOKESTATIC)
        )
        assertRefused(WEBVIEW, "android.webkit.WebView", uses("android/webkit/WebView"))

        // Exactly these rows carry build plan 2.7's names; everything else is an added protection.
        assertEquals(
            setOf(
                "NET java/net/Socket []",
                "NET java/net/ServerSocket []",
                "NET java/net/DatagramSocket []",
                "NET java/net/HttpURLConnection []",
                "NET java/net/URL [openConnection]",
                "NET javax/net/** []",
                "NET okhttp3/** []",
                "NET android/net/LocalSocket []",
                "PROCESS java/lang/Runtime [exec]",
                "PROCESS java/lang/ProcessBuilder []",
                "CODELOAD dalvik/system/*ClassLoader []",
                "CODELOAD java/lang/System [load, loadLibrary]",
                "WEBVIEW android/webkit/** []"
            ),
            ForbiddenApi.BANS.filter { it.named }.map { "${it.rule} ${it.type} ${it.methods}" }.toSet()
        )
    }

    @Test
    fun addedProtectionsAreRefused() {
        assertRefused(WEBVIEW, "androidx.webkit.WebViewCompat", uses("androidx/webkit/WebViewCompat"))
        // NET
        assertRefused(NET, "java.net.URLConnection", uses("java/net/URLConnection"))
        assertRefused(NET, "java.net.http.HttpTimeoutException", uses("java/net/http/HttpTimeoutException"))
        assertRefused(NET, "java.nio.channels.DatagramChannel", uses("java/nio/channels/DatagramChannel"))
        assertRefused(NET, "android.net.http.HttpEngine", uses("android/net/http/HttpEngine"))
        assertRefused(NET, "android.net.nsd.NsdManager", uses("android/net/nsd/NsdManager"))
        assertRefused(
            NET,
            "android.net.Network.openConnection",
            calls("android/net/Network", "openConnection", "(Ljava/net/URL;)Ljava/net/URLConnection;")
        )
        assertRefused(NET, "android.system.Os.socket", calls(OS, "socket", "(III)Ljava/io/FileDescriptor;", STATIC))
        assertRefused(
            NET,
            "android.system.Os.recvmsg",
            calls(OS, "recvmsg", "(Ljava/io/FileDescriptor;Landroid/system/StructMsghdr;I)I", STATIC)
        )
        assertRefused(NET, "android.system.UnixSocketAddress", uses("android/system/UnixSocketAddress"))
        assertRefused(NET, "android.app.DownloadManager", uses("android/app/DownloadManager"))
        assertRefused(NET, "android.app.DownloadManager\$Request", uses("android/app/DownloadManager\$Request"))
        assertRefused(NET, "io.ktor.client.HttpClient", uses("io/ktor/client/HttpClient"))
        assertRefused(NET, "org.apache.hc.core5.http.HttpHost", uses("org/apache/hc/core5/http/HttpHost"))
        assertRefused(NET, "java.util.logging.SocketHandler", uses("java/util/logging/SocketHandler"))
        // PROCESS
        assertRefused(
            PROCESS,
            "android.system.Os.execv",
            calls(OS, "execv", "(Ljava/lang/String;[Ljava/lang/String;)V", STATIC)
        )
        assertRefused(PROCESS, "java.lang.Process", uses("java/lang/Process"))
        assertRefused(PROCESS, "java.lang.ProcessBuilder\$Redirect", uses("java/lang/ProcessBuilder\$Redirect"))
        // CODELOAD
        assertRefused(
            CODELOAD,
            "java.lang.Runtime.loadLibrary",
            calls("java/lang/Runtime", "loadLibrary", STRING_TO_VOID)
        )
        assertRefused(CODELOAD, "dalvik.system.DexFile", uses("dalvik/system/DexFile"))
        assertRefused(CODELOAD, "java.security.SecureClassLoader", uses("java/security/SecureClassLoader"))
        assertRefused(CODELOAD, "java.net.URLClassLoader", uses("java/net/URLClassLoader"))
        assertRefused(NET, "java.net.URLClassLoader", uses("java/net/URLClassLoader"))
        assertRefused(CODELOAD, "$LOOKUP_DOTTED.defineClass", calls(LOOKUP, "defineClass", "([B)Ljava/lang/Class;"))
        assertRefused(
            CODELOAD,
            "$LOOKUP_DOTTED.defineHiddenClassWithClassData",
            calls(LOOKUP, "defineHiddenClassWithClassData", "([BLjava/lang/Object;Z[L$LOOKUP\$ClassOption;)L$LOOKUP;")
        )
        assertRefused(
            CODELOAD,
            "io.x.MyActivity.createPackageContext",
            calls("io/x/MyActivity", "createPackageContext", "(Ljava/lang/String;I)Landroid/content/Context;")
        )
        assertRefused(
            CODELOAD,
            "android.content.Context.createContextForSplit",
            calls("android/content/Context", "createContextForSplit", "(Ljava/lang/String;)Landroid/content/Context;")
        )
        assertRefused(
            CODELOAD,
            "android.app.Instrumentation.newActivity",
            calls(
                "android/app/Instrumentation",
                "newActivity",
                "(Ljava/lang/ClassLoader;Ljava/lang/String;Landroid/content/Intent;)Landroid/app/Activity;"
            )
        )
        assertRefused(
            CODELOAD,
            "io.x.MyInstrumentation.newApplication",
            calls(
                "io/x/MyInstrumentation",
                "newApplication",
                "(Ljava/lang/ClassLoader;Ljava/lang/String;Landroid/content/Context;)Landroid/app/Application;"
            )
        )
        assertRefused(
            CODELOAD,
            "android.os.Debug.attachJvmtiAgent",
            calls(
                "android/os/Debug",
                "attachJvmtiAgent",
                "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/ClassLoader;)V",
                STATIC
            )
        )
        assertRefused(CODELOAD, "android.app.NativeActivity", made(superName = "android/app/NativeActivity"))
        // REFLECT
        assertRefused(
            REFLECT,
            "java.lang.Class.newInstance",
            calls("java/lang/Class", "newInstance", "()Ljava/lang/Object;")
        )
        assertRefused(
            REFLECT,
            "java.lang.ClassLoader.loadClass",
            calls("java/lang/ClassLoader", "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;")
        )
        assertRefused(
            REFLECT,
            "java.lang.reflect.Constructor.newInstance",
            calls("java/lang/reflect/Constructor", "newInstance", "([Ljava/lang/Object;)Ljava/lang/Object;")
        )
        assertRefused(
            REFLECT,
            "$LOOKUP_DOTTED.findVirtual",
            calls(LOOKUP, "findVirtual", "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/invoke/MethodType;)$HANDLE")
        )
        assertRefused(
            REFLECT,
            "$LOOKUP_DOTTED.bind",
            calls(LOOKUP, "bind", "(Ljava/lang/Object;Ljava/lang/String;Ljava/lang/invoke/MethodType;)$HANDLE")
        )
        assertRefused(
            REFLECT,
            "$LOOKUP_DOTTED.unreflect",
            calls(LOOKUP, "unreflect", "(Ljava/lang/reflect/Method;)$HANDLE")
        )
        assertRefused(
            REFLECT,
            "kotlin.reflect.KFunction.call",
            calls("kotlin/reflect/KFunction", "call", "([Ljava/lang/Object;)Ljava/lang/Object;", INTERFACE, true)
        )
        assertRefused(
            REFLECT,
            "kotlin.reflect.full.KCallables.callSuspend",
            calls(
                "kotlin/reflect/full/KCallables",
                "callSuspend",
                "(Lkotlin/reflect/KCallable;[Ljava/lang/Object;Lkotlin/coroutines/Continuation;)Ljava/lang/Object;",
                STATIC
            )
        )
    }

    @Test
    fun xmlMayBeReadFromStreamsButNotFromAddresses() {
        val documentBuilder = "javax/xml/parsers/DocumentBuilder"
        val reader = "org/xml/sax/XMLReader"
        val inputSource = "org/xml/sax/InputSource"
        val streamSource = "javax/xml/transform/stream/StreamSource"
        assertRefused(
            NET,
            "javax.xml.parsers.DocumentBuilder.parse",
            calls(documentBuilder, "parse", "(Ljava/lang/String;)Lorg/w3c/dom/Document;")
        )
        assertClean(calls(documentBuilder, "parse", "(Ljava/io/InputStream;)Lorg/w3c/dom/Document;"))
        assertRefused(
            NET,
            "javax.xml.parsers.SAXParser.parse",
            calls("javax/xml/parsers/SAXParser", "parse", "(Ljava/lang/String;Lorg/xml/sax/helpers/DefaultHandler;)V")
        )
        assertRefused(NET, "org.xml.sax.XMLReader.parse", calls(reader, "parse", STRING_TO_VOID, INTERFACE, true))
        assertClean(calls(reader, "parse", "(Lorg/xml/sax/InputSource;)V", INTERFACE, true))
        assertRefused(NET, "org.xml.sax.InputSource.<init>", calls(inputSource, "<init>", STRING_TO_VOID, SPECIAL))
        assertClean(calls(inputSource, "<init>", "(Ljava/io/InputStream;)V", SPECIAL))
        assertRefused(NET, "org.xml.sax.InputSource.setSystemId", calls(inputSource, "setSystemId", STRING_TO_VOID))
        assertRefused(
            NET,
            "javax.xml.transform.stream.StreamSource.<init>",
            calls(streamSource, "<init>", STRING_TO_VOID, SPECIAL)
        )
        assertClean(calls(streamSource, "<init>", "(Ljava/io/InputStream;)V", SPECIAL))
        assertRefused(
            NET,
            "javax.xml.transform.stream.StreamSource.setSystemId",
            calls(streamSource, "setSystemId", STRING_TO_VOID)
        )
    }

    @Test
    fun connectivityCheckIsAllowed() {
        assertClean(calls("android/net/Network", "getNetworkHandle", "()J"))
        assertClean(made(field = "Landroid/net/Network;"))
        assertClean(calls("android/net/ConnectivityManager", "getActiveNetwork", "()Landroid/net/Network;"))
        assertClean(
            calls(
                "android/net/ConnectivityManager",
                "getNetworkCapabilities",
                "(Landroid/net/Network;)Landroid/net/NetworkCapabilities;"
            )
        )
    }

    @Test
    fun everyPlaceAClassCanNameATypeIsRead() {
        val socket = "java/net/Socket"
        val descriptor = "L$socket;"
        val places = mapOf(
            "superclass" to made(superName = socket),
            "interface" to made(interfaces = arrayOf(socket)),
            "field type" to made(field = descriptor),
            "parameter type" to made(descriptor = "($descriptor)V"),
            "return type (array)" to made(descriptor = "()[[$descriptor"),
            "throws" to made(exceptions = arrayOf(socket)),
            "NEW" to uses(socket),
            "ANEWARRAY" to made { visitTypeInsn(Opcodes.ANEWARRAY, socket) },
            "CHECKCAST to an array" to made { visitTypeInsn(Opcodes.CHECKCAST, "[$descriptor") },
            "INSTANCEOF" to made { visitTypeInsn(Opcodes.INSTANCEOF, socket) },
            "field owner" to made { visitFieldInsn(Opcodes.GETSTATIC, socket, "x", "I") },
            "field instruction type" to made { visitFieldInsn(Opcodes.GETSTATIC, HOLDER, "x", descriptor) },
            "method owner" to calls(socket, "close", "()V"),
            "method argument" to calls(HOLDER, "x", "($descriptor)V", STATIC),
            "multi-dimensional array" to made { visitMultiANewArrayInsn("[[$descriptor", 2) },
            "caught type" to made {
                val start = Label()
                val end = Label()
                visitTryCatchBlock(start, end, end, socket)
                visitLabel(start)
                visitInsn(Opcodes.NOP)
                visitLabel(end)
            }
        )
        for ((place, bytes) in places) {
            assertEquals(place, setOf("NET java.net.Socket"), ForbiddenApi.scan(bytes).map(::key).toSet())
        }
        // The class's own name is not checked; references to it would be.
        assertClean(made(name = "okhttp3/Made"))
    }

    @Test
    fun classLiteralAndHandlesAreSeen() {
        assertRefused(NET, "java.net.Socket", made { visitLdcInsn(Type.getObjectType("java/net/Socket")) })
        assertRefused(NET, "java.net.Socket", made { visitLdcInsn(Type.getMethodType("(Ljava/net/Socket;)V")) })
        val openConnection =
            Handle(Opcodes.H_INVOKEVIRTUAL, "java/net/URL", "openConnection", "()Ljava/net/URLConnection;", false)
        assertRefused(NET, "java.net.URL.openConnection", made { visitLdcInsn(openConnection) })
        // A method reference such as URL::openConnection: the banned method is only a bootstrap argument.
        val reference = made {
            visitInvokeDynamicInsn(
                "get",
                "(Ljava/lang/Object;)Ljava/util/function/Supplier;",
                METAFACTORY,
                Type.getMethodType("()Ljava/lang/Object;"),
                openConnection,
                Type.getMethodType("()Ljava/lang/Object;")
            )
        }
        assertRefused(NET, "java.net.URL.openConnection", reference)
        // A dynamic constant wrapping another, wrapping a handle on Runtime.exec.
        val execDescriptor = "(Ljava/lang/String;)Ljava/lang/Process;"
        val exec = Handle(Opcodes.H_INVOKEVIRTUAL, "java/lang/Runtime", "exec", execDescriptor, false)
        val inner = ConstantDynamic("inner", "Ljava/lang/invoke/MethodHandle;", CONSTANT_INVOKE, exec)
        val outer = ConstantDynamic("outer", "Ljava/lang/Object;", CONSTANT_INVOKE, inner)
        assertRefused(PROCESS, "java.lang.Runtime.exec", made { visitLdcInsn(outer) })
        // A field handle names no method, but its owner and type are still read.
        val field = Handle(Opcodes.H_GETSTATIC, HOLDER, "socket", "Ljava/net/Socket;", false)
        assertEquals(setOf("NET java.net.Socket"), ForbiddenApi.scan(made { visitLdcInsn(field) }).map(::key).toSet())
    }

    @Test
    fun lambdasAndStringTemplatesPass() {
        val lambda = Handle(Opcodes.H_INVOKESTATIC, MADE, "lambda\$0", "(Ljava/lang/String;)Ljava/lang/String;", false)
        assertClean(
            made {
                visitInvokeDynamicInsn(
                    "apply",
                    "()Ljava/util/function/Function;",
                    METAFACTORY,
                    Type.getMethodType("(Ljava/lang/Object;)Ljava/lang/Object;"),
                    lambda,
                    Type.getMethodType("(Ljava/lang/String;)Ljava/lang/String;")
                )
                visitLdcInsn("x")
                visitInvokeDynamicInsn(
                    "makeConcatWithConstants",
                    "(Ljava/lang/String;)Ljava/lang/String;",
                    STRING_CONCAT,
                    "\u0001!"
                )
            }
        )
    }

    @Test
    fun loadLibraryDetail() {
        val sqlcipher = Grant("android/core/database", CODELOAD, "loadLibrary:sqlcipher", "SQLCipher (step 8)")
        val ruleWide = Grant("android/core/database", CODELOAD, why = "every other CODELOAD call")
        val everything = listOf(
            sqlcipher,
            ruleWide,
            Grant("android/core/database", CODELOAD, NOT_A_CONSTANT, "never grantable"),
            Grant("android/core/database", CODELOAD, "load:(path)", "never grantable")
        )

        // A constant loaded just before the call names the library, and only that library's grant allows it.
        val constant = ForbiddenApi.scan(loadLibrary { visitLdcInsn("sqlcipher") })
        assertEquals(listOf("loadLibrary:sqlcipher"), constant.map { it.detail })
        assertEquals(emptyList<Finding>(), ForbiddenApi.ungranted(constant, listOf(sqlcipher)))
        assertEquals(constant, ForbiddenApi.ungranted(constant, listOf(ruleWide)))
        val runtime = made {
            visitMethodInsn(Opcodes.INVOKESTATIC, "java/lang/Runtime", "getRuntime", "()Ljava/lang/Runtime;", false)
            visitLdcInsn("sqlcipher")
            visitMethodInsn(Opcodes.INVOKEVIRTUAL, "java/lang/Runtime", "loadLibrary", STRING_TO_VOID, false)
        }
        assertEquals(listOf("loadLibrary:sqlcipher"), ForbiddenApi.scan(runtime).map { it.detail })

        // Anything else is "(not a constant)", which no grant allows (critique 1.7).
        val notConstant = mapOf(
            "a variable" to loadLibrary { visitVarInsn(Opcodes.ALOAD, 0) },
            "a constant, then a variable" to loadLibrary {
                visitLdcInsn("sqlcipher")
                visitVarInsn(Opcodes.ASTORE, 1)
                visitVarInsn(Opcodes.ALOAD, 1)
            },
            "a constant, then another instruction" to loadLibrary {
                visitLdcInsn("sqlcipher")
                visitInsn(Opcodes.DUP)
                visitInsn(Opcodes.POP)
            },
            "a constant, then a number" to loadLibrary {
                visitLdcInsn("sqlcipher")
                visitLdcInsn(1)
            },
            "a constant, then a label (a jump may land there)" to loadLibrary {
                visitLdcInsn("sqlcipher")
                line(7)
            },
            "a method handle" to made {
                visitLdcInsn(Handle(Opcodes.H_INVOKESTATIC, "java/lang/System", "loadLibrary", STRING_TO_VOID, false))
            },
            "real compiler: a parameter" to trap("LoadLibraryVariableTrap"),
            "real compiler: one of two constants" to trap("LoadLibraryChoiceTrap")
        )
        for ((case, bytes) in notConstant) {
            val findings = ForbiddenApi.scan(bytes)
            assertEquals(case, listOf(NOT_A_CONSTANT), findings.map { it.detail })
            assertEquals(case, findings, ForbiddenApi.ungranted(findings, everything))
        }

        // System.load takes a path, which no grant allows either.
        val load = ForbiddenApi.scan(
            made {
                visitLdcInsn("/data/local/tmp/x.so")
                visitMethodInsn(Opcodes.INVOKESTATIC, "java/lang/System", "load", STRING_TO_VOID, false)
            }
        )
        assertEquals(listOf("load:(path)"), load.map { it.detail })
        assertEquals(load, ForbiddenApi.ungranted(load, everything))

        // A library name cannot break the report into lines, and such a name is never grantable.
        val broken = ForbiddenApi.scan(loadLibrary { visitLdcInsn("a\nb") }).single()
        assertEquals("loadLibrary:a\\u000ab", broken.detail)
        assertTrue(broken.line(), '\n' !in broken.line())
        val brokenGrant = Grant("android/core/database", CODELOAD, broken.detail, "made up")
        assertEquals(listOf(broken), ForbiddenApi.ungranted(listOf(broken), listOf(brokenGrant)))
    }

    @Test
    fun findingsNameTheirSourceAndKeepTheFirst() {
        val twice = made {
            line(13)
            visitTypeInsn(Opcodes.NEW, "java/net/Socket")
            line(14)
            visitTypeInsn(Opcodes.NEW, "java/net/Socket")
        }
        assertEquals(
            listOf("[NET] io.x.Made (Made.kt:13) uses java.net.Socket"),
            ForbiddenApi.scan(twice).map { it.line() }
        )
        val field = "Ljava/net/Socket;"
        assertEquals("Made.kt", ForbiddenApi.scan(made(field = field)).single().source)
        assertEquals("?", ForbiddenApi.scan(made(field = field, source = null)).single().source)
        // The superclass is read before the file name is known; it still gets the file name.
        assertEquals("Made.kt", ForbiddenApi.scan(made(superName = "java/net/Socket")).single().source)
        assertEquals(
            "[CODELOAD] io.x.Made (Made.kt) uses java.lang.System.loadLibrary (loadLibrary:sqlcipher)",
            ForbiddenApi.scan(loadLibrary { visitLdcInsn("sqlcipher") }).single().line()
        )
        val network = Finding(
            NET,
            "io.github.obhijatra.app.GateTrapNetwork",
            "GateTrapNetwork.kt:13",
            "java.net.HttpURLConnection"
        )
        assertEquals(
            "[NET] io.github.obhijatra.app.GateTrapNetwork (GateTrapNetwork.kt:13) uses java.net.HttpURLConnection",
            network.line()
        )
        assertEquals("io.x.Made", ForbiddenApi.className(made()))
    }

    @Test
    fun unreadableClassStopsTheScan() {
        val valid = made()
        val newer = valid.copyOf()
        newer[6] = 0
        newer[7] = 99 // class-file major version 99: newer than ASM 9.9 reads
        val cases = mapOf(
            "empty" to ByteArray(0),
            "not a class" to "not a class file".toByteArray(),
            "cut short" to valid.copyOf(12),
            "too new" to newer
        )
        for ((case, bytes) in cases) {
            expectUnreadable(case) { ForbiddenApi.scan(bytes) }
            expectUnreadable(case) { ForbiddenApi.className(bytes) }
        }
    }

    @Test
    fun everyBanIsWellFormed() {
        val bans = ForbiddenApi.BANS
        assertEquals("no row twice", bans.size, bans.toSet().size)
        assertEquals("every rule has rows", ApiRule.entries.toSet(), bans.map { it.rule }.toSet())
        for (ban in bans) {
            for (pattern in listOf(ban.type) + ban.except) {
                val wellFormed = pattern.isNotBlank() && '.' !in pattern && !pattern.startsWith("/") &&
                    !pattern.endsWith("/") && "//" !in pattern
                assertTrue("$ban: '$pattern' is not an internal-name pattern", wellFormed)
            }
            assertTrue("$ban: only a type row may have exceptions", ban.except.isEmpty() || ban.methods.isEmpty())
            for (method in ban.methods) {
                val name = method.substringBefore('(')
                assertTrue("$ban: '$name' is not a method name", name.isNotBlank() && name.none { it in "./;" })
            }
            // Each row refuses what it names, and a row with no pattern also refuses nested classes.
            val owners =
                listOf(concrete(ban.type)) + if ('*' in ban.type) emptyList() else listOf(ban.type + "\$Nested")
            for (owner in owners) {
                if (ban.methods.isEmpty()) assertRefused(ban.rule, dotted(owner), uses(owner))
                for (method in ban.methods) {
                    val name = concrete(method.substringBefore('('))
                    val arguments = if ('(' in method) method.substringAfter('(').removeSuffix("*") else ""
                    assertRefused(ban.rule, "${dotted(owner)}.$name", calls(owner, name, "($arguments)V"))
                }
            }
        }
    }

    @Test
    fun methodBanOwnersAreFinalOrGlobbed() {
        // Bytecode names the receiver's compile-time type as a call's owner. So a method ban holds only if no class
        // of ours can stand in for its owner: the owner is final, cannot be constructed, is a pattern, or any class
        // that extends or implements it is refused itself.
        val reasons = mapOf(
            "**" to (Why.PATTERN to "any owner: the method name alone is refused"),
            "kotlin/reflect/**" to (Why.PATTERN to "every kotlin.reflect type, so KFunction and KProperty1 too"),
            "java/net/URL" to (Why.FINAL to "final class (javap android-37.2); java.net is refused as a type too"),
            "android/net/Network" to (Why.HIDDEN_CONSTRUCTOR to "constructor not public (javap android-37.2)"),
            "android/system/Os" to (Why.FINAL to "final class (javap android-37.2)"),
            "android/os/Debug" to (Why.FINAL to "final class (javap android-37.2)"),
            "java/lang/Runtime" to (Why.HIDDEN_CONSTRUCTOR to "constructor not public (javap android-37.2)"),
            "java/lang/System" to (Why.FINAL to "final class (javap android-37.2)"),
            "java/lang/Class" to (Why.FINAL to "final class (javap android-37.2)"),
            "java/lang/reflect/Method" to (Why.FINAL to "final class (javap android-37.2)"),
            "java/lang/reflect/Constructor" to (Why.FINAL to "final class (javap android-37.2)"),
            LOOKUP to (Why.FINAL to "final class (javap android-37.2)"),
            "java/lang/ClassLoader" to (Why.SUBCLASS_REFUSED to "abstract class; a subclass is refused"),
            "javax/xml/parsers/DocumentBuilder" to (Why.SUBCLASS_REFUSED to "abstract class; a subclass is refused"),
            "javax/xml/parsers/SAXParser" to (Why.SUBCLASS_REFUSED to "abstract class; a subclass is refused"),
            "org/xml/sax/XMLReader" to (Why.SUBCLASS_REFUSED to "interface; an implementation is refused"),
            "org/xml/sax/InputSource" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "javax/xml/transform/stream/StreamSource" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused")
        )
        val methodBans = ForbiddenApi.BANS.filter { it.methods.isNotEmpty() }
        assertEquals(
            "every owner of a method ban needs a reason here",
            reasons.keys,
            methodBans.map { it.type }.toSet()
        )
        for ((owner, reason) in reasons) {
            val (why, text) = reason
            assertTrue("$owner: give a reason", text.isNotBlank())
            // The JDK's own copy of a java.* or javax.* class confirms what javap said of Android's.
            val jdk = if (owner.startsWith("android/") || '*' in owner) null else Class.forName(dotted(owner))
            when (why) {
                Why.PATTERN -> assertTrue(owner, '*' in owner)

                Why.FINAL -> jdk?.let { assertTrue(owner, Modifier.isFinal(it.modifiers)) }

                Why.HIDDEN_CONSTRUCTOR -> jdk?.let { type ->
                    val open =
                        type.declaredConstructors.filter {
                            Modifier.isPublic(it.modifiers) || Modifier.isProtected(it.modifiers)
                        }
                    assertEquals(owner, emptyList<Any>(), open)
                }

                Why.SUBCLASS_REFUSED -> {
                    val expected =
                        methodBans.filter { it.type == owner }.map { "${it.rule} ${dotted(owner)} (subclass)" }.toSet()
                    assertEquals(
                        owner,
                        expected,
                        ForbiddenApi.scan(made(superName = owner)).map(::key).toSet() - CLASS_LOADER_CODELOAD
                    )
                    assertEquals(
                        owner,
                        expected,
                        ForbiddenApi.scan(made(interfaces = arrayOf(owner))).map(::key).toSet() - CLASS_LOADER_CODELOAD
                    )
                }
            }
        }
        // ClassLoader also keeps its own rule: a class loader of ours is CODELOAD as well as REFLECT.
        assertRefused(CODELOAD, "java.lang.ClassLoader", made(superName = "java/lang/ClassLoader"))
    }

    // ---- Grants

    @Test
    fun grantLinesRoundTrip() {
        val network = Grant("android/core/network", NET, why = "the network module (build plan 2.7)")
        assertEquals("NET\t*\tthe network module (build plan 2.7)", network.line())
        assertEquals(network, Grant.parse(network.line(), "android/core/network"))
        val library = Grant("android/core/database", CODELOAD, "loadLibrary:sqlcipher", "SQLCipher\tstep 8")
        assertEquals(library, Grant.parse(library.line(), "android/core/database"))
        // The module always comes from the task, never from the line.
        assertEquals("android/app", Grant.parse(network.line(), "android/app").module)
        for (bad in listOf("", "NET", "NET\t*", "FTP\t*\twhy", "net\t*\twhy")) {
            try {
                Grant.parse(bad, "android/app")
                fail("expected '$bad' to be refused")
            } catch (expected: IllegalArgumentException) {
                assertTrue(expected.message.orEmpty(), expected.message.orEmpty().contains("grant line"))
            }
        }
    }

    @Test
    fun grantAppliesOnlyToItsModuleAndRule() {
        val grants = listOf(Grant("android/core/network", NET, why = "the network module (build plan 2.7)"))

        // Each scan task receives only its own module's grants, as lines (CodeGates); this is that step.
        fun grantsOf(module: String) = grants.filter { it.module == module }.map { Grant.parse(it.line(), module) }

        val socket = ForbiddenApi.scan(trap("SocketTrap"))
        assertEquals(emptyList<Finding>(), ForbiddenApi.ungranted(socket, grantsOf("android/core/network")))
        assertEquals(socket, ForbiddenApi.ungranted(socket, grantsOf("android/app")))
        assertEquals(socket, ForbiddenApi.ungranted(socket, grantsOf("spikes/s-18-1/core/network")))
        val exec = ForbiddenApi.scan(trap("RuntimeExecTrap"))
        assertEquals(exec, ForbiddenApi.ungranted(exec, grantsOf("android/core/network")))
        // One reference can break two rules (URLClassLoader: NET and CODELOAD); a NET grant covers only NET.
        val loader = ForbiddenApi.scan(uses("java/net/URLClassLoader"))
        assertEquals(listOf(CODELOAD), ForbiddenApi.ungranted(loader, grantsOf("android/core/network")).map { it.rule })
    }

    @Test
    fun loadLibraryGrantNamesOneLibrary() {
        val sqlcipher = ForbiddenApi.scan(trap("LoadLibraryConstantTrap"))
        val other = ForbiddenApi.scan(loadLibrary { visitLdcInsn("crypto") })
        val dexLoader = ForbiddenApi.scan(uses("dalvik/system/DexClassLoader"))
        val library = Grant("android/core/database", CODELOAD, "loadLibrary:sqlcipher", "SQLCipher (step 8)")
        val ruleWide = Grant("android/core/database", CODELOAD, why = "rule-wide")

        assertEquals(emptyList<Finding>(), ForbiddenApi.ungranted(sqlcipher, listOf(library)))
        assertEquals(other, ForbiddenApi.ungranted(other, listOf(library)))
        assertEquals(dexLoader, ForbiddenApi.ungranted(dexLoader, listOf(library)))
        // A rule-wide CODELOAD grant allows no library at all, but does cover the rule's other findings.
        assertEquals(sqlcipher, ForbiddenApi.ungranted(sqlcipher, listOf(ruleWide)))
        assertEquals(other, ForbiddenApi.ungranted(other, listOf(ruleWide)))
        assertEquals(emptyList<Finding>(), ForbiddenApi.ungranted(dexLoader, listOf(ruleWide)))
        // A library grant under another rule allows nothing.
        assertEquals(sqlcipher, ForbiddenApi.ungranted(sqlcipher, listOf(library.copy(rule = NET))))
    }

    @Test
    fun staleBadAndDuplicateGrantsFail() {
        val modules = setOf("android", "android/app", "android/engine/api")

        fun problems(vararg grants: Grant) = ForbiddenApiGrants.problems(grants.toList(), "android", modules)

        // A grant for one of this build's projects is fine; one for another build's folder is left alone.
        assertEquals(
            emptyList<String>(),
            problems(Grant("android/app", NET, why = "made up"), Grant("spikes/s-18-1/app", NET, why = "the spike"))
        )
        // The spike build, in turn, leaves android/'s grants alone.
        assertEquals(
            emptyList<String>(),
            ForbiddenApiGrants.problems(
                listOf(Grant("android/core/network", NET, why = "network")),
                "spikes/s-18-1",
                setOf("spikes/s-18-1", "spikes/s-18-1/app")
            )
        )
        assertOneProblem(
            "forbidden-API grant android/core/network NET *: no project of this build is in that folder",
            problems(Grant("android/core/network", NET, why = "the network module"))
        )
        for (detail in listOf("loadLibrary:../x", NOT_A_CONSTANT, "load:(path)", "*", "loadLibrary:")) {
            assertOneProblem(
                "forbidden-API grant android/app CODELOAD $detail: a detail must be loadLibrary:<library name>",
                problems(Grant("android/app", CODELOAD, detail, "made up"))
            )
        }
        assertOneProblem(
            "forbidden-API grant android/app NET loadLibrary:sqlcipher: only a CODELOAD grant may name a library",
            problems(Grant("android/app", NET, "loadLibrary:sqlcipher", "made up"))
        )
        val grant = Grant("android/app", CODELOAD, "loadLibrary:sqlcipher", "SQLCipher")
        assertOneProblem(
            "forbidden-API grant android/app CODELOAD loadLibrary:sqlcipher is listed more than once",
            problems(grant, grant.copy(why = "again"))
        )
        assertEquals(emptyList<String>(), problems(grant, grant.copy(detail = "loadLibrary:crypto")))
        assertOneProblem(
            "forbidden-API grant android/app NET * gives no reason",
            problems(Grant("android/app", NET, why = " "))
        )
        assertOneProblem("the reason (why) must be a single line", problems(Grant("android/app", NET, why = "a\nb")))
    }

    @Test
    fun committedGrantsAreValid() {
        // Stale grants are caught by the real build, which knows its projects; here every other check runs.
        val grants = ForbiddenApiGrants.ALL
        assertEquals(
            emptyList<String>(),
            ForbiddenApiGrants.problems(grants, "android", grants.map { it.module }.toSet())
        )
        for (grant in grants) assertEquals(grant, Grant.parse(grant.line(), grant.module))
    }

    // ---- Helpers

    private enum class Why { PATTERN, FINAL, HIDDEN_CONSTRUCTOR, SUBCLASS_REFUSED }

    /** A finding as "RULE reference" or "RULE reference (detail)". */
    private fun key(finding: Finding): String =
        "${finding.rule} ${finding.reference}" + (finding.detail?.let { " ($it)" } ?: "")

    private fun trap(name: String): ByteArray {
        val path = "io/github/obhijatra/buildlogic/forbiddentraps/$name.class"
        val stream = javaClass.classLoader.getResourceAsStream(path)
            ?: throw AssertionError("the trap class $path is not on the test classpath")
        return stream.use { it.readBytes() }
    }

    /**
     * A made-up class, written with ASM: one static method `trap` whose code is [code] followed by RETURN. ASM does
     * not check the code, and the class is never loaded, so the stack need not add up.
     */
    private fun made(
        name: String = MADE,
        superName: String = "java/lang/Object",
        interfaces: Array<String>? = null,
        field: String? = null,
        descriptor: String = "()V",
        exceptions: Array<String>? = null,
        source: String? = "Made.kt",
        code: MethodVisitor.() -> Unit = {}
    ): ByteArray {
        val writer = ClassWriter(0)
        writer.visit(Opcodes.V17, Opcodes.ACC_PUBLIC or Opcodes.ACC_SUPER, name, null, superName, interfaces)
        source?.let { writer.visitSource(it, null) }
        field?.let { writer.visitField(Opcodes.ACC_PUBLIC, "value", it, null, null).visitEnd() }
        val method = writer.visitMethod(Opcodes.ACC_PUBLIC or Opcodes.ACC_STATIC, "trap", descriptor, null, exceptions)
        method.visitCode()
        method.code()
        method.visitInsn(Opcodes.RETURN)
        method.visitMaxs(8, 8)
        method.visitEnd()
        writer.visitEnd()
        return writer.toByteArray()
    }

    /** A made-up class that creates an instance of [type]. */
    private fun uses(type: String): ByteArray = made { visitTypeInsn(Opcodes.NEW, type) }

    /** A made-up class that calls [owner].[name]. */
    private fun calls(
        owner: String,
        name: String,
        descriptor: String,
        opcode: Int = Opcodes.INVOKEVIRTUAL,
        isInterface: Boolean = false
    ): ByteArray = made { visitMethodInsn(opcode, owner, name, descriptor, isInterface) }

    /** A made-up class whose code is [code] followed by System.loadLibrary. */
    private fun loadLibrary(code: MethodVisitor.() -> Unit): ByteArray = made {
        code()
        visitMethodInsn(Opcodes.INVOKESTATIC, "java/lang/System", "loadLibrary", STRING_TO_VOID, false)
    }

    /** A line number, which ASM writes with a label of its own. */
    private fun MethodVisitor.line(number: Int) {
        val label = Label()
        visitLabel(label)
        visitLineNumber(number, label)
    }

    private fun assertRefused(rule: ApiRule, reference: String, bytes: ByteArray) {
        val found = ForbiddenApi.scan(bytes)
        assertTrue(
            "expected [$rule] ... uses $reference, found ${found.map { it.line() }}",
            found.any { it.rule == rule && it.reference == reference }
        )
    }

    private fun assertClean(bytes: ByteArray) {
        assertEquals(emptyList<String>(), ForbiddenApi.scan(bytes).map { it.line() })
    }

    private fun assertOneProblem(expected: String, problems: List<String>) {
        assertEquals("expected one problem containing \"$expected\": $problems", 1, problems.size)
        assertTrue("expected \"$expected\" in: ${problems.single()}", expected in problems.single())
    }

    private fun expectUnreadable(case: String, block: () -> Unit) {
        try {
            block()
            fail("$case: expected UnreadableClassException")
        } catch (expected: UnreadableClassException) {
            assertTrue(case, expected.message.orEmpty().isNotBlank())
        }
    }

    /** A pattern turned into one name it matches: `**` becomes two levels, `*` one letter. */
    private fun concrete(pattern: String): String = pattern.replace("**", "x/Y").replace("*", "X")

    private fun dotted(internalName: String): String = internalName.replace('/', '.')

    private companion object {
        const val MADE = "io/x/Made"
        const val HOLDER = "io/x/Holder"
        const val TRAPS = "io.github.obhijatra.buildlogic.forbiddentraps"
        const val OS = "android/system/Os"
        const val LOOKUP = "java/lang/invoke/MethodHandles\$Lookup"
        const val LOOKUP_DOTTED = "java.lang.invoke.MethodHandles\$Lookup"
        const val HANDLE = "Ljava/lang/invoke/MethodHandle;"
        const val STRING_TO_VOID = "(Ljava/lang/String;)V"
        const val NOT_A_CONSTANT = "loadLibrary:(not a constant)"
        const val CLASS_LOADER_CODELOAD = "CODELOAD java.lang.ClassLoader (subclass)"
        const val STATIC = Opcodes.INVOKESTATIC
        const val SPECIAL = Opcodes.INVOKESPECIAL
        const val INTERFACE = Opcodes.INVOKEINTERFACE

        val METAFACTORY = Handle(
            Opcodes.H_INVOKESTATIC,
            "java/lang/invoke/LambdaMetafactory",
            "metafactory",
            "(L$LOOKUP;Ljava/lang/String;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodType;" +
                "${HANDLE}Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;",
            false
        )
        val STRING_CONCAT = Handle(
            Opcodes.H_INVOKESTATIC,
            "java/lang/invoke/StringConcatFactory",
            "makeConcatWithConstants",
            "(L$LOOKUP;Ljava/lang/String;Ljava/lang/invoke/MethodType;Ljava/lang/String;[Ljava/lang/Object;)" +
                "Ljava/lang/invoke/CallSite;",
            false
        )
        val CONSTANT_INVOKE = Handle(
            Opcodes.H_INVOKESTATIC,
            "java/lang/invoke/ConstantBootstraps",
            "invoke",
            "(L$LOOKUP;Ljava/lang/String;Ljava/lang/Class;$HANDLE[Ljava/lang/Object;)Ljava/lang/Object;",
            false
        )
    }
}
