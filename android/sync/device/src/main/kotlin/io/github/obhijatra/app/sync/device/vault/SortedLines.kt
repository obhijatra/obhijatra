// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.utf8
import java.io.ByteArrayOutputStream
import java.io.InputStream

/**
 * Lines of a CSV file that arrive in one order and are read in another. They are kept as the bytes that they
 * will be in the file, end to end: as texts, a list of 100,000 rows would take several times as much memory.
 */
internal class SortedLines(places: Int) {
    private val bytes = Bytes()
    private val starts = IntArray(places)
    private val lengths = IntArray(places)

    fun add(place: Int, fields: List<String>) {
        val line = line(fields)
        starts[place] = bytes.size()
        lengths[place] = line.size
        bytes.write(line, 0, line.size)
    }

    fun read(head: List<String>, order: Sequence<Int>): InputStream = object : InputStream() {
        private val rest = order.iterator()
        private var from = line(head)
        private var at = 0
        private var end = from.size

        override fun read(): Int = if (more()) from[at++].toInt() and 0xff else -1

        override fun read(into: ByteArray, offset: Int, length: Int): Int {
            if (length == 0) return 0
            if (!more()) return -1
            val n = minOf(length, end - at)
            from.copyInto(into, offset, at, at + n)
            at += n
            return n
        }

        /** Goes on to the next line when this one has been read. */
        private fun more(): Boolean {
            if (at < end) return true
            if (!rest.hasNext()) return false
            val place = rest.next()
            from = bytes.inside()
            at = starts[place]
            end = at + lengths[place]
            return true
        }
    }

    private class Bytes : ByteArrayOutputStream() {
        /** Without a copy: it is as large as the file. */
        fun inside(): ByteArray = buf
    }

    private companion object {
        val special = Regex("[\",\r\n]")

        fun line(fields: List<String>): ByteArray = buildString {
            fields.forEachIndexed { i, field ->
                if (i > 0) append(',')
                val quoted = special.containsMatchIn(field)
                if (quoted) append('"').append(field.replace("\"", "\"\"")).append('"') else append(field)
            }
            append("\r\n")
        }.utf8()
    }
}
