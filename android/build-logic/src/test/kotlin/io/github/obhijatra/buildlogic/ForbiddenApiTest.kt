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
 * What the gate against forbidden calls finds in a class. Real output of the Kotlin compiler comes from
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
            "LoadLibraryConstantTrap" to setOf("CODELOAD java.lang.System.loadLibrary(sqlcipher)"),
            "LoadLibraryVariableTrap" to setOf("CODELOAD java.lang.System.loadLibrary(?)"),
            "LoadLibraryChoiceTrap" to setOf("CODELOAD java.lang.System.loadLibrary(?)"),
            "ForNameTrap" to setOf("REFLECT java.lang.Class.forName"),
            "MethodInvokeTrap" to setOf("REFLECT java.lang.reflect.Method.invoke"),
            "InetTrap" to setOf("NET java.net.InetAddress", "NET java.net.InetAddress.getByName"),
            "SocketChannelTrap" to setOf("NET java.nio.channels.SocketChannel"),
            "SslCatchTrap" to setOf("NET javax.net.ssl.SSLException"),
            "HttpClientTrap" to setOf("NET java.net.http.HttpClient"),
            "ClassLoaderSubclassTrap" to setOf(
                "CODELOAD extends java.lang.ClassLoader",
                "REFLECT extends java.lang.ClassLoader"
            ),
            "LookupBindTrap" to setOf("REFLECT $LOOKUP_DOTTED.bind", "PROCESS java.lang.Process")
        )
        for ((name, keys) in expected) {
            val findings = ForbiddenApi.scan(trap(name))
            assertEquals(name, keys, findings.map(::key).toSet())
            for (finding in findings) {
                assertEquals("$TRAPS.$name", finding.className)
                assertEquals(finding.text(), "$TRAP_FOLDER/Traps.kt", finding.sourcePath)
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
    fun networkProgramsCodeAndWebPagesAreRefused() {
        assertRefused(NET, "java.net.Socket", uses("java/net/Socket"))
        assertRefused(NET, "java.net.ServerSocket", uses("java/net/ServerSocket"))
        assertRefused(NET, "java.net.DatagramSocket", uses("java/net/DatagramSocket"))
        assertRefused(NET, "java.net.HttpURLConnection", uses("java/net/HttpURLConnection"))
        assertRefused(
            NET,
            "java.net.URL",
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
            "java.lang.System.loadLibrary(?)",
            calls("java/lang/System", "loadLibrary", STRING_TO_VOID, Opcodes.INVOKESTATIC)
        )
        assertRefused(
            CODELOAD,
            "java.lang.System.load(?)",
            calls("java/lang/System", "load", STRING_TO_VOID, Opcodes.INVOKESTATIC)
        )
        assertRefused(WEBVIEW, "android.webkit.WebView", uses("android/webkit/WebView"))
    }

    @Test
    fun waysRoundAreRefused() {
        assertRefused(WEBVIEW, "androidx.webkit.WebViewCompat", uses("androidx/webkit/WebViewCompat"))
        // NET
        assertRefused(NET, "java.net.URLConnection", uses("java/net/URLConnection"))
        assertRefused(NET, "java.net.http.HttpTimeoutException", uses("java/net/http/HttpTimeoutException"))
        assertRefused(NET, "java.nio.channels.DatagramChannel", uses("java/nio/channels/DatagramChannel"))
        assertRefused(NET, "android.net.http.HttpEngine", uses("android/net/http/HttpEngine"))
        assertRefused(NET, "android.net.nsd.NsdManager", uses("android/net/nsd/NsdManager"))
        assertRefused(NET, "android.net.VpnService\$Builder", uses("android/net/VpnService\$Builder"))
        // Nobody had thought of this one, which speaks to any server that it is told: so all of android.net is refused.
        assertRefused(
            NET,
            "android.net.ipsec.ike.IkeSessionParams\$Builder",
            uses("android/net/ipsec/ike/IkeSessionParams\$Builder")
        )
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
        assertRefused(NET, "android.location.Geocoder", uses("android/location/Geocoder"))
        assertRefused(
            NET,
            "android.speech.SpeechRecognizer",
            calls(
                "android/speech/SpeechRecognizer",
                "createSpeechRecognizer",
                "(Landroid/content/Context;)Landroid/speech/SpeechRecognizer;",
                STATIC
            )
        )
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
            "java.lang.Runtime.loadLibrary(?)",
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
            "android.app.Instrumentation",
            calls(
                "android/app/Instrumentation",
                "newActivity",
                "(Ljava/lang/ClassLoader;Ljava/lang/String;Landroid/content/Intent;)Landroid/app/Activity;"
            )
        )
        assertRefused(CODELOAD, "android.app.Instrumentation", made(superName = "android/app/Instrumentation"))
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
        // A call names the class that the compiler knows, not what it implements. These are in Android too.
        for (other in listOf("Parser", "XMLFilter", "helpers.XMLFilterImpl", "helpers.ParserAdapter")) {
            val owner = "org/xml/sax/$other".replace('.', '/')
            assertRefused(NET, "org.xml.sax.$other.parse", calls(owner, "parse", STRING_TO_VOID))
            assertClean(calls(owner, "parse", "(Lorg/xml/sax/InputSource;)V"))
        }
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
    fun soundAndFilmMayBePlayedFromFilesButNotFromAddresses() {
        val uri = "Landroid/content/Context;Landroid/net/Uri;"
        for (name in listOf("MediaPlayer", "MediaMetadataRetriever", "MediaExtractor")) {
            val player = "android/media/$name"
            for (arguments in listOf("Ljava/lang/String;", "Ljava/lang/String;Ljava/util/Map;", uri)) {
                val refused = calls(player, "setDataSource", "($arguments)V")
                assertRefused(NET, "android.media.$name.setDataSource", refused)
            }
            for (arguments in listOf("Ljava/io/FileDescriptor;", "Landroid/media/MediaDataSource;")) {
                assertClean(calls(player, "setDataSource", "($arguments)V"))
            }
        }
        val player = "Landroid/media/MediaPlayer;"
        assertRefused(
            NET,
            "android.media.MediaPlayer.create",
            calls("android/media/MediaPlayer", "create", "($uri)$player", STATIC)
        )
        // A sound that is part of the app.
        assertClean(calls("android/media/MediaPlayer", "create", "(Landroid/content/Context;I)$player", STATIC))
        assertRefused(NET, "android.widget.VideoView", uses("android/widget/VideoView"))
        assertRefused(NET, "android.media.AsyncPlayer", uses("android/media/AsyncPlayer"))
    }

    @Test
    fun theListOfFileEndingsBesideTheWebViewIsAllowed() {
        assertClean(uses("android/webkit/MimeTypeMap"))
        assertRefused(WEBVIEW, "android.webkit.MimeTypeMapper", uses("android/webkit/MimeTypeMapper"))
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
        assertClean(made(superName = "android/net/ConnectivityManager\$NetworkCallback"))
        assertClean(uses("android/net/NetworkRequest\$Builder"))
        assertClean(uses("android/net/Uri\$Builder"))
        assertClean(calls("android/net/LinkProperties", "getRoutes", "()Ljava/util/List;"))
        assertClean(calls("android/net/RouteInfo", "hasGateway", "()Z"))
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
        assertRefused(NET, "java.net.URL", made { visitLdcInsn(openConnection) })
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
        assertRefused(NET, "java.net.URL", reference)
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
    fun aNativeLibraryIsFoundByItsNameOrNotAtAll() {
        val constant = ForbiddenApi.scan(loadLibrary { visitLdcInsn("sqlcipher") })
        assertEquals(listOf("java.lang.System.loadLibrary(sqlcipher)"), constant.map { it.api })
        val runtime = made {
            visitMethodInsn(Opcodes.INVOKESTATIC, "java/lang/Runtime", "getRuntime", "()Ljava/lang/Runtime;", false)
            visitLdcInsn("sqlcipher")
            visitMethodInsn(Opcodes.INVOKEVIRTUAL, "java/lang/Runtime", "loadLibrary", STRING_TO_VOID, false)
        }
        assertEquals(listOf("java.lang.Runtime.loadLibrary(sqlcipher)"), ForbiddenApi.scan(runtime).map { it.api })

        val unknown = mapOf(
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
        for ((case, bytes) in unknown) {
            assertEquals(case, listOf("java.lang.System.loadLibrary(?)"), ForbiddenApi.scan(bytes).map { it.api })
        }
        // A path is not a name, even if it is a constant.
        val load = made {
            visitLdcInsn("/data/local/tmp/x.so")
            visitMethodInsn(Opcodes.INVOKESTATIC, "java/lang/System", "load", STRING_TO_VOID, false)
        }
        assertEquals(listOf("java.lang.System.load(?)"), ForbiddenApi.scan(load).map { it.api })
        // A name cannot break the report into lines.
        val broken = ForbiddenApi.scan(loadLibrary { visitLdcInsn("a\nb") }).single()
        assertEquals("java.lang.System.loadLibrary(a\\u000ab)", broken.api)
    }

    @Test
    fun findingsSayWhereTheyAreAndKeepTheFirstLine() {
        val twice = made {
            line(13)
            visitTypeInsn(Opcodes.NEW, "java/net/Socket")
            line(14)
            visitTypeInsn(Opcodes.NEW, "java/net/Socket")
        }
        val once = ForbiddenApi.scan(twice).single()
        assertEquals("[NET] io.x.Made (Made.kt:13) uses java.net.Socket", once.text())
        assertEquals("io/x/Made.kt", once.sourcePath)
        // The type of a field has no line, but the code may have one.
        val field = made(field = "Ljava/net/Socket;") {
            line(21)
            visitTypeInsn(Opcodes.NEW, "java/net/Socket")
        }
        assertEquals("[NET] io.x.Made (Made.kt:21) uses java.net.Socket", ForbiddenApi.scan(field).single().text())
        // The superclass is read before the name of the file is known.
        val extended = ForbiddenApi.scan(made(superName = "org/xml/sax/InputSource")).single()
        assertEquals("[NET] io.x.Made (Made.kt) extends org.xml.sax.InputSource", extended.text())
        val nowhere = ForbiddenApi.scan(made(field = "Ljava/net/Socket;", source = null)).single()
        assertEquals("[NET] io.x.Made (?) uses java.net.Socket", nowhere.text())
        assertEquals(null, nowhere.sourcePath)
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
        val bans = ApiBans.ALL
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
                    val library = if (owner in LOADERS && name in setOf("load", "loadLibrary")) "(?)" else ""
                    assertRefused(ban.rule, "${dotted(owner)}.$name$library", calls(owner, name, "($arguments)V"))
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
            "java/net/Inet*Address" to (Why.PATTERN to "Inet4Address and Inet6Address too; no constructor is public"),
            "kotlin/reflect/**" to (Why.PATTERN to "every kotlin.reflect type, so KFunction and KProperty1 too"),
            "android/net/Network" to (Why.HIDDEN_CONSTRUCTOR to "constructor not public (javap android-37.2)"),
            "android/media/MediaPlayer" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "android/media/MediaMetadataRetriever" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "android/media/MediaExtractor" to (Why.FINAL to "final class (javap android-37.1)"),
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
            "org/xml/sax/XMLFilter" to (Why.SUBCLASS_REFUSED to "interface; an implementation is refused"),
            "org/xml/sax/Parser" to (Why.SUBCLASS_REFUSED to "interface; an implementation is refused"),
            "org/xml/sax/helpers/XMLFilterImpl" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "org/xml/sax/helpers/ParserAdapter" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "org/xml/sax/helpers/XMLReaderAdapter" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "org/xmlpull/v1/sax2/Driver" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "org/xml/sax/InputSource" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused"),
            "javax/xml/transform/stream/StreamSource" to (Why.SUBCLASS_REFUSED to "open class; a subclass is refused")
        )
        val methodBans = ApiBans.ALL.filter { it.methods.isNotEmpty() }
        assertEquals(
            "every owner of a method ban needs a reason here",
            reasons.keys,
            methodBans.map { it.type }.toSet()
        )
        for ((owner, reason) in reasons) {
            val (why, text) = reason
            assertTrue("$owner: give a reason", text.isNotBlank())
            // The JDK's own copy of a class confirms what javap said of Android's, if it has one.
            val isOnlyInAndroid = owner.startsWith("android/") || owner.startsWith("org/xmlpull/")
            val jdk = if (isOnlyInAndroid || '*' in owner) null else Class.forName(dotted(owner))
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
                        methodBans.filter { it.type == owner }.map { "${it.rule} extends ${dotted(owner)}" }.toSet()
                    assertEquals(
                        owner,
                        expected,
                        ForbiddenApi.scan(made(superName = owner)).map(::key).toSet()
                    )
                    assertEquals(
                        owner,
                        expected,
                        ForbiddenApi.scan(made(interfaces = arrayOf(owner))).map(::key).toSet()
                    )
                }
            }
        }
    }

    // ---- Helpers

    private enum class Why { PATTERN, FINAL, HIDDEN_CONSTRUCTOR, SUBCLASS_REFUSED }

    /** A finding without its place: "NET java.net.Socket". */
    private fun key(finding: Finding): String =
        "${finding.rule} ${if (finding.isExtended) "extends " else ""}${finding.api}"

    private fun trap(name: String): ByteArray {
        val path = "$TRAP_FOLDER/$name.class"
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

    private fun assertRefused(rule: ApiRule, api: String, bytes: ByteArray) {
        val found = ForbiddenApi.scan(bytes)
        assertTrue(
            "expected [$rule] and $api, found ${found.map { it.text() }}",
            found.any { it.rule == rule && it.api == api }
        )
    }

    private fun assertClean(bytes: ByteArray) {
        assertEquals(emptyList<String>(), ForbiddenApi.scan(bytes).map { it.text() })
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

    private companion object {
        const val MADE = "io/x/Made"
        const val HOLDER = "io/x/Holder"
        val LOADERS = setOf("java/lang/System", "java/lang/Runtime")
        const val TRAPS = "io.github.obhijatra.buildlogic.forbiddentraps"
        const val TRAP_FOLDER = "io/github/obhijatra/buildlogic/forbiddentraps"
        const val OS = "android/system/Os"
        const val LOOKUP = "java/lang/invoke/MethodHandles\$Lookup"
        const val LOOKUP_DOTTED = "java.lang.invoke.MethodHandles\$Lookup"
        const val HANDLE = "Ljava/lang/invoke/MethodHandle;"
        const val STRING_TO_VOID = "(Ljava/lang/String;)V"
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
