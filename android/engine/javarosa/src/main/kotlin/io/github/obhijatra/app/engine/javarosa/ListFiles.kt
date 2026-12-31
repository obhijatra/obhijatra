// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormFiles
import java.io.BufferedReader
import java.io.FilterInputStream
import java.io.IOException
import java.io.InputStream
import java.io.InputStreamReader
import java.io.Reader
import java.nio.charset.CharacterCodingException
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import org.javarosa.core.model.instance.TreeElement
import org.kxml2.kdom.Document

/** A list file is not what its name says. */
internal class BadList(message: String) : IOException(message)

/** The lists that came with a form as files. Each is read once, when the form is opened. */
internal class ListFiles(private val files: FormFiles) {
    private val tables = HashMap<String, ListTable>()

    fun table(name: String): ListTable = tables.getOrPut(name) {
        when (name.substringAfterLast('.').lowercase()) {
            "geojson", "json" -> read(name) { GeoJson.read(readerOf(it)) }
            else -> read(name) { Csv.read(readerOf(it)) }
        }
    }

    /** An XML list may have any shape, so it is given to the form engine as it is. */
    fun tree(name: String): TreeElement = read(name) { stream ->
        val document: Document = Xml.read(stream.readBytes(), FormErrorCode.FORM_NOT_XML)
        XmlLists.rootOf(document.rootElement)
    }

    private fun <T> read(name: String, use: (InputStream) -> T): T {
        val stream = open(name) ?: throw FormException(FormErrorCode.FORM_FILE_MISSING, mapOf("name" to name))
        return stream.use {
            try {
                use(LimitedStream(it))
            } catch (e: CharacterCodingException) {
                throw unreadable(name, "it is not UTF-8 text", e)
            } catch (e: IOException) {
                throw unreadable(name, e.message.orEmpty(), e)
            } catch (e: FormException) {
                throw unreadable(name, e.code.key, e)
            }
        }
    }

    private fun open(name: String): InputStream? = try {
        files.open(name)
    } catch (e: IOException) {
        throw unreadable(name, e.message.orEmpty(), e)
    }

    private fun unreadable(name: String, reason: String, cause: Exception) =
        FormException(FormErrorCode.FORM_FILE_UNREADABLE, mapOf("name" to name, "reason" to reason), cause)

    private fun readerOf(stream: InputStream): Reader = BufferedReader(
        InputStreamReader(
            stream,
            StandardCharsets.UTF_8.newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
        )
    )

    /** Ends a file that would fill the phone's memory. */
    private class LimitedStream(stream: InputStream) : FilterInputStream(stream) {
        private var left = MOST_BYTES

        private fun counted(count: Int): Int {
            left -= maxOf(count, 0)
            if (left < 0) throw BadList("it is larger than 50 MiB")
            return count
        }

        override fun read(): Int = super.read().also { if (it >= 0) counted(1) }

        override fun read(b: ByteArray, off: Int, len: Int): Int = counted(super.read(b, off, len))
    }

    private companion object {
        const val MOST_BYTES = 50L * 1024 * 1024
    }
}

/** Reads CSV as spreadsheets write it: commas, semicolons, tabs or bars, and quotes around cells that hold one. */
internal object Csv {
    private val DELIMITERS = charArrayOf(',', ';', '\t', '|')
    private const val MOST_SHARED = 20_000
    private const val BYTE_ORDER_MARK = 0xFEFF

    fun read(reader: Reader): ListTable {
        reader.mark(1)
        if (reader.read() != BYTE_ORDER_MARK) reader.reset()
        val delimiter = delimiterOf(reader)
        val shared = HashMap<String, String>()
        val rows = CsvRows(reader, delimiter) { cell ->
            // Lists repeat the same words over and over: districts, kinds, yes and no.
            shared[cell] ?: cell.also { if (shared.size < MOST_SHARED) shared[it] = it }
        }
        val columns = rows.next() ?: return ListTable(emptyList(), emptyList())
        return ListTable(columns.map(String::trim), generateSequence(rows::next).map { it.toTypedArray() }.toList())
    }

    /** The one that stands in the first line most often, outside quotes. */
    private fun delimiterOf(reader: Reader): Char {
        val header = 64 * 1024
        reader.mark(header)
        val counts = IntArray(DELIMITERS.size)
        var isQuoted = false
        for (i in 0 until header - 1) {
            val c = reader.read()
            if (c < 0 || (!isQuoted && (c == '\n'.code || c == '\r'.code))) break
            if (c == '"'.code) isQuoted = !isQuoted
            val at = DELIMITERS.indexOf(c.toChar())
            if (!isQuoted && at >= 0) counts[at]++
        }
        reader.reset()
        return DELIMITERS[counts.indices.maxByOrNull { counts[it] } ?: 0]
    }
}

private class CsvRows(private val reader: Reader, private val delimiter: Char, private val keep: (String) -> String) {
    private var waiting = NONE

    private fun read(): Int = if (waiting == NONE) reader.read() else waiting.also { waiting = NONE }

    /** The cells of the next line that is not empty; null after the last one. */
    fun next(): List<String>? {
        while (true) {
            val row = line() ?: return null
            if (row.size > 1 || row[0].isNotEmpty()) return row
        }
    }

    private fun line(): List<String>? {
        val row = ArrayList<String>()
        val cell = StringBuilder()
        var c = read()
        if (c < 0) return null
        while (true) {
            when {
                c == '"'.code && cell.isEmpty() -> quoted(cell)

                c == delimiter.code -> {
                    row.add(keep(cell.toString()))
                    cell.setLength(0)
                }

                c < 0 || c == '\n'.code || c == '\r'.code -> {
                    if (c == '\r'.code) read().let { if (it != '\n'.code) waiting = it }
                    row.add(keep(cell.toString()))
                    return row
                }

                else -> cell.append(c.toChar())
            }
            c = read()
        }
    }

    private fun quoted(cell: StringBuilder) {
        while (true) {
            val c = read()
            if (c < 0) throw BadList("a quotation mark is not closed")
            if (c == '"'.code) {
                val after = read()
                if (after != '"'.code) {
                    waiting = after
                    return
                }
            }
            cell.append(c.toChar())
        }
    }

    private companion object {
        const val NONE = -2
    }
}
