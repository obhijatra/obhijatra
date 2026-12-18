// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormRefusedException
import io.github.obhijatra.app.engine.api.RefusalReason
import java.nio.ByteBuffer
import java.nio.charset.CharacterCodingException
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets

/**
 * Safety checks that run BEFORE JavaRosa sees a form (ADR-18 D7.6a; test plan TM-03).
 *
 * JavaRosa reads every form as UTF-8, whatever the XML declaration says, and passes the text to
 * its XML parser. This check reads the bytes the same way, but strictly:
 * - a UTF-16 or UTF-32 byte-order mark, bytes that are not valid UTF-8, or a NUL character (which
 *   is how UTF-16 text without a byte-order mark looks when read as UTF-8) is refused: NOT_UTF8;
 * - a document type declaration or an entity declaration is refused anywhere in the text, in any
 *   letter case, also after a UTF-8 byte-order mark and also inside comments: DOCTYPE.
 * JavaRosaFormEngine checks a private copy of the caller's bytes and hands that same copy to
 * JavaRosa; nothing is stripped.
 */
internal object FormGuard {
    fun check(formXml: ByteArray) {
        if (startsWith(formXml, 0xFE, 0xFF) || startsWith(formXml, 0xFF, 0xFE)) {
            refuse(RefusalReason.NOT_UTF8, "it starts with a UTF-16 or UTF-32 byte-order mark")
        }
        val text = try {
            StandardCharsets.UTF_8.newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
                .decode(ByteBuffer.wrap(formXml))
                .toString()
        } catch (e: CharacterCodingException) {
            refuse(RefusalReason.NOT_UTF8, "it is not valid UTF-8")
        }
        if (text.indexOf('\u0000') >= 0) refuse(RefusalReason.NOT_UTF8, "it contains a NUL character")
        if (text.contains("<!DOCTYPE", ignoreCase = true)) {
            refuse(RefusalReason.DOCTYPE, "it contains a document type declaration")
        }
        if (text.contains("<!ENTITY", ignoreCase = true)) {
            refuse(RefusalReason.DOCTYPE, "it contains an entity declaration")
        }
    }

    private fun startsWith(bytes: ByteArray, first: Int, second: Int): Boolean =
        bytes.size >= 2 && bytes[0] == first.toByte() && bytes[1] == second.toByte()

    private fun refuse(reason: RefusalReason, detail: String): Nothing = throw FormRefusedException(reason, detail)
}
