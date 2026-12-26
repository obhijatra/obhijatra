// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.io.Reader

/** Reads the places of a GeoJSON file as rows: the position as the ODK format writes it, and the properties. */
internal object GeoJson {
    fun read(reader: Reader): ListTable {
        val columns = LinkedHashMap<String, Int>()
        val rows = ArrayList<Map<String, String>>()
        JsonReader(reader).eachOf("features") { feature ->
            val row = rowOf(feature as? Map<*, *> ?: throw BadList("a feature is not an object"))
            for (name in row.keys) columns.putIfAbsent(name, columns.size)
            rows.add(row)
        }
        val names = columns.keys.toList()
        return ListTable(names, rows.map { row -> Array(names.size) { row[names[it]].orEmpty() } })
    }

    private fun rowOf(feature: Map<*, *>): Map<String, String> {
        val row = LinkedHashMap<String, String>()
        (feature["geometry"] as? Map<*, *>)?.let { row["geometry"] = placeOf(it) }
        (feature["properties"] as? Map<*, *>)?.forEach { (name, value) -> row[name.toString()] = textOf(value) }
        feature["id"]?.let { row["id"] = textOf(it) }
        return row
    }

    private fun placeOf(geometry: Map<*, *>): String {
        val coordinates = geometry["coordinates"] as? List<*> ?: throw BadList("a place has no coordinates")
        return when (geometry["type"]) {
            "Point" -> pointOf(coordinates)
            "LineString" -> coordinates.joinToString(";") { pointOf(it) }
            "Polygon" -> (coordinates.firstOrNull() as? List<*>).orEmpty().joinToString(";") { pointOf(it) }
            else -> throw BadList("only points, lines and areas can be read")
        }
    }

    /** GeoJSON writes the longitude first. */
    private fun pointOf(point: Any?): String {
        val (longitude, latitude) = (point as? List<*>)?.takeIf { it.size >= 2 }
            ?: throw BadList("a place has no coordinates")
        return "${textOf(latitude)} ${textOf(longitude)} 0 0"
    }

    private fun textOf(value: Any?): String = value?.toString().orEmpty()
}

/** A small JSON reader. Numbers stay the texts they are, since nothing here reckons with them. */
internal class JsonReader(private val reader: Reader) {
    private var next = reader.read()

    /** Calls [use] with each item of the list [name] at the top, one after another, to hold only one in memory. */
    fun eachOf(name: String, use: (Any?) -> Unit) {
        if (skipBlanks() == BYTE_ORDER_MARK) take()
        var isFound = false
        members { key ->
            if (key == name) {
                isFound = true
                items { use(value(1)) }
            } else {
                value(1)
            }
        }
        if (!isFound) throw BadList("it has no $name")
        if (skipBlanks() >= 0) throw bad()
    }

    /** The whole text at once. */
    fun all(): Any? = value(1).also { if (skipBlanks() >= 0) throw bad() }

    private fun bad() = BadList("it is not JSON")

    private fun take(): Int = next.also { next = reader.read() }

    private fun skipBlanks(): Int {
        while (next == ' '.code || next == '\n'.code || next == '\r'.code || next == '\t'.code) take()
        return next
    }

    private fun expect(c: Char) {
        if (skipBlanks() != c.code) throw bad()
        take()
    }

    private fun members(use: (String) -> Unit) {
        expect('{')
        separated('}') {
            skipBlanks()
            val name = text()
            expect(':')
            use(name)
        }
    }

    private fun items(use: () -> Unit) {
        expect('[')
        separated(']', use)
    }

    private fun separated(end: Char, use: () -> Unit) {
        if (skipBlanks() == end.code) {
            take()
            return
        }
        while (true) {
            use()
            val c = skipBlanks()
            take()
            if (c == end.code) return
            if (c != ','.code) throw bad()
        }
    }

    private fun value(depth: Int): Any? {
        if (depth > MOST_LEVELS) throw BadList("it is nested too deeply")
        return when (skipBlanks()) {
            '{'.code -> LinkedHashMap<String, Any?>().also { map -> members { map[it] = value(depth + 1) } }
            '['.code -> ArrayList<Any?>().also { list -> items { list.add(value(depth + 1)) } }
            '"'.code -> text()
            else -> word()
        }
    }

    private fun word(): String? {
        val word = StringBuilder()
        while (next >= 0 && (next.toChar().isLetterOrDigit() || next.toChar() in "+-.")) word.append(take().toChar())
        val text = word.toString()
        if (text == "null") return null
        if (text != "true" && text != "false" && text.toDoubleOrNull() == null) throw bad()
        return text
    }

    private fun text(): String {
        if (take() != '"'.code) throw bad()
        val text = StringBuilder()
        while (true) {
            when (val c = take()) {
                -1 -> throw bad()
                '"'.code -> return text.toString()
                '\\'.code -> text.append(escaped())
                else -> text.append(c.toChar())
            }
        }
    }

    private fun escaped(): Char = when (val c = take().toChar()) {
        '"', '\\', '/' -> c
        'n' -> '\n'
        't' -> '\t'
        'r' -> '\r'
        'b' -> '\b'
        'f' -> '\u000C'
        'u' -> String(CharArray(4) { take().toChar() }).toIntOrNull(16)?.toChar() ?: throw bad()
        else -> throw bad()
    }

    private companion object {
        const val MOST_LEVELS = 100
        const val BYTE_ORDER_MARK = 0xFEFF
    }
}
