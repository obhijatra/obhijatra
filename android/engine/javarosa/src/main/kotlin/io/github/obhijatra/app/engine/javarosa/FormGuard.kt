// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException

/**
 * Safety checks that run BEFORE any XML parser sees a form (ADR-18 D7.6a; test plan TM-03).
 *
 * A form is read as UTF-8, whatever its XML declaration says:
 * - a UTF-16 or UTF-32 byte-order mark or a NUL character (which is how UTF-16 text without a byte-order mark
 *   looks when read as UTF-8) is refused here, and other bytes that are not UTF-8 while the XML is read;
 * - a document type declaration or an entity declaration is refused anywhere in the text, in any letter case,
 *   also after a UTF-8 byte-order mark and also inside comments.
 *
 * It works on the bytes, so a large form is not copied for it.
 */
internal object FormGuard {
    private val DECLARATIONS = listOf("<!DOCTYPE", "<!ENTITY")

    fun check(bytes: ByteArray, malformed: FormErrorCode = FormErrorCode.FORM_NOT_XML) {
        val isWide = startsWith(bytes, 0xFE, 0xFF) || startsWith(bytes, 0xFF, 0xFE)
        if (isWide || bytes.any { it == 0.toByte() }) throw FormException(malformed)
        if (declaresTypes(bytes)) throw FormException(FormErrorCode.FORM_HAS_DOCTYPE)
    }

    fun declaresTypes(text: String): Boolean = DECLARATIONS.any { text.contains(it, ignoreCase = true) }

    private fun declaresTypes(bytes: ByteArray): Boolean {
        for (at in 0 until bytes.size - 1) {
            if (bytes[at] != '<'.code.toByte() || bytes[at + 1] != '!'.code.toByte()) continue
            if (DECLARATIONS.any { matches(bytes, at, it) }) return true
        }
        return false
    }

    private fun matches(bytes: ByteArray, at: Int, wanted: String): Boolean = at + wanted.length <= bytes.size &&
        wanted.indices.all { bytes[at + it].toInt().toChar().uppercaseChar() == wanted[it] }

    private fun startsWith(bytes: ByteArray, first: Int, second: Int): Boolean =
        bytes.size >= 2 && bytes[0] == first.toByte() && bytes[1] == second.toByte()
}
