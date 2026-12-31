// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.objectweb.asm.ClassReader

/**
 * One use of a refused API in one compiled class.
 *
 * [className] and [api] are written as in source code: the type, for a refused method followed by ".method", and for a
 * native library by its name, as in "java.lang.System.loadLibrary(sqlcipher)", or by "(?)" when only the running app
 * would know the name. [file] is the source file that the class says it comes from. [line] is missing where a class
 * has none, for example at the type of a field. [isExtended] is true if the class extends or implements [api].
 */
data class Finding(
    val rule: ApiRule,
    val className: String,
    val file: String?,
    val line: Int?,
    val api: String,
    val isExtended: Boolean = false
) {
    /** Where the class comes from, as a path below a source folder: "io/github/obhijatra/app/MainActivity.kt". */
    val sourcePath: String? get() = file?.let { className.substringBeforeLast('.', "").replace('.', '/') + "/$it" }

    /** For reports: "[NET] io.x.Trap (Trap.kt:13) uses java.net.Socket". */
    fun text(): String {
        val place = listOfNotNull(file ?: "?", line).joinToString(":")
        return "[$rule] $className ($place) ${if (isExtended) "extends" else "uses"} $api"
    }
}

/** A class file that cannot be read, for example one newer than the reader knows. Never a pass: a gap. */
class UnreadableClassException(message: String, cause: Throwable?) : Exception(message, cause)

/** Finds what ApiBans refuses in our own compiled classes. ForbiddenApiGrants says what is allowed all the same. */
object ForbiddenApi {
    const val CODE = "OBHIJATRA_FORBIDDEN_API"

    /** The first four bytes of every class file. */
    private val magic = byteArrayOf(0xCA.toByte(), 0xFE.toByte(), 0xBA.toByte(), 0xBE.toByte())
    private val matchers = ApiBans.ALL.map(::Matcher)

    fun scan(bytes: ByteArray): List<Finding> = reading(bytes) { reader ->
        ClassScanner(matchers).also { reader.accept(it, ClassReader.SKIP_FRAMES) }.findings()
    }

    fun className(bytes: ByteArray): String = reading(bytes) { dotted(it.className) }

    /** Whatever the reader cannot cope with becomes one exception, so that a strange class never passes. */
    private fun <T> reading(bytes: ByteArray, block: (ClassReader) -> T): T {
        if (bytes.size < magic.size || magic.indices.any { bytes[it] != magic[it] }) {
            throw UnreadableClassException("not a class file: it does not start with 0xCAFEBABE", null)
        }
        try {
            return block(ClassReader(bytes))
        } catch (error: RuntimeException) {
            throw UnreadableClassException(error.message ?: error.javaClass.name, error)
        } catch (error: StackOverflowError) {
            throw UnreadableClassException("its constants nest too deeply", error)
        }
    }
}
