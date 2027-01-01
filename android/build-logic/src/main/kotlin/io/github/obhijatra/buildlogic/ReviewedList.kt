// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

/**
 * A page in docs/security with a table of what the app may do. The table says exactly what the merged manifests say:
 * one row more or less, on either side, fails the build (ManifestRules).
 *
 * A row belongs to a module ("android/app") and to "all" build types or to some ("debug, shrunk"). The columns
 * [compared] are compared letter by letter, so they are written exactly as the check prints them. The last columns are
 * for people, and may not be empty.
 */
enum class ReviewedList(val path: String, private val compared: List<String>, private val explained: List<String>) {
    EXPORTED(
        "docs/security/exported-components.md",
        listOf("Kind", "Component", "Permission needed", "Actions", "Categories", "Data"),
        listOf("Why, and what guards it")
    ),
    REQUESTS(
        "docs/security/permissions.md",
        listOf("Element", "Name", "Limits"),
        listOf("Brought by", "Why")
    );

    /** One line of the table. [key] holds the compared columns as they are written. */
    data class Row(val module: String, val buildTypes: Set<String>?, val key: String, val line: Int) {
        fun isFor(module: String, buildType: String): Boolean =
            module == this.module && (buildTypes == null || buildType in buildTypes)
    }

    private val columns = listOf("Module", "Build types") + compared + explained

    /** Reads the page. Fails with IllegalArgumentException("line N: ...") on the first thing that is not in order. */
    fun read(page: String): List<Row> {
        val lines = page.lines()
        val heading = lines.indices.filter { cells(lines[it]) == columns }
        require(heading.size == 1) { "line 1: there has to be one table with the columns ${columns.joinToString()}" }
        val rows = lines.withIndex().drop(heading.single() + 1).takeWhile { it.value.startsWith("|") }
        require(rows.isNotEmpty() && cells(rows.first().value).all { it.isNotEmpty() && it.all('-'::equals) }) {
            "line ${heading.single() + 2}: the line |---|---| has to follow the names of the columns"
        }
        val read = rows.drop(1).map { (index, text) -> row(text, index + 1) }
        for ((row, other) in read.flatMap { a -> read.map { b -> a to b } }) {
            val isTwice = row.line < other.line && row.module == other.module && row.key == other.key &&
                (row.buildTypes == null || other.buildTypes == null || row.buildTypes.any { it in other.buildTypes })
            require(!isTwice) { "line ${other.line}: says the same as line ${row.line}" }
        }
        return read
    }

    private fun row(text: String, line: Int): Row {
        val cells = cells(text)
        require(cells.size == columns.size) { "line $line: ${cells.size} cells, not ${columns.size}" }
        val empty = cells.zip(columns).firstOrNull { (cell, _) -> cell.isEmpty() || cell == "?" }
        require(empty == null) { "line $line: nothing is said under ${empty?.second}" }
        // A web page could hide text, or move the borders of the cells, with these.
        require(text.none { it in "\\<>&" }) { "line $line: \\ < > and & may not stand in a row" }
        val types = cells[1].takeIf { it != "all" }?.split(", ")?.toSet()
        return Row(cells[0], types, cells.subList(2, 2 + compared.size).joinToString(" | "), line)
    }

    /** What has to be in the table and is not, and the other way round. [found] are keys. */
    fun compare(found: Collection<String>, rows: List<Row>, module: String, buildType: String): List<String> {
        val listed = rows.filter { it.isFor(module, buildType) }
        val news = found.toSet() - listed.map { it.key }.toSet()
        val gone = listed.filter { it.key !in found }
        return news.sorted().map { "not in $path: ${paste(it, module, buildType)}" } +
            gone.map { "not in the merged manifest, but in line ${it.line} of $path: ${it.key}" }
    }

    /** A row to copy into the table, with a "?" where a person has to say something. */
    fun paste(key: String, module: String, buildType: String): String =
        (listOf(module, buildType, key) + explained.map { "?" }).joinToString(" | ", "| ", " |")

    private companion object {
        fun cells(line: String): List<String> = if (line.length < 2 || !line.startsWith("|") || !line.endsWith("|")) {
            emptyList()
        } else {
            line.substring(1, line.length - 1).split("|").map { it.trim() }
        }
    }
}

/**
 * How a value from a manifest is written in a table: "-" stands for none, and whatever would break the table or would
 * not be seen on a web page (spaces, | ; , % ` \ < > & and all but plain letters, digits and signs) becomes %XX for each
 * of its bytes. So every value is written in exactly one way.
 */
internal object ListCell {
    private const val NONE = "-"
    private const val ESCAPED = "%|;,`\\<>&"

    fun value(text: String): String =
        if (text == NONE) "%2D" else text.toByteArray().joinToString("", transform = ::byte)

    private fun byte(byte: Byte): String {
        val code = byte.toInt() and 0xFF
        val isPlain = code in 0x21..0x7E && code.toChar() !in ESCAPED
        return if (isPlain) code.toChar().toString() else "%%%02X".format(code)
    }

    /** Several values that belong together in any order. */
    fun values(texts: Collection<String>): String =
        texts.map(::value).distinct().sorted().joinToString(", ").ifEmpty { NONE }

    /** Attributes as "name=value" words. */
    fun attributes(pairs: List<Pair<String, String>>): String =
        pairs.sortedBy { it.first }.joinToString(" ") { (name, value) -> "$name=${value(value)}" }.ifEmpty { NONE }
}
