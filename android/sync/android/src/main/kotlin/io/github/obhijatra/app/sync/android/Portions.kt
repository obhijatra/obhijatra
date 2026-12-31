// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.database.Cursor

/**
 * Goes through the result of a query without ever holding much of it.
 *
 * SQLCipher's cursor copies all rows of a result into memory at once and has no setting against it: a video,
 * kept in pieces of 1 MiB, would fill a small phone. So the sizes of the next rows are looked up first, and
 * only as many rows are fetched as fit. SQLite then still has their pages at hand and need not decrypt them
 * again. What does cost time is passing over the rows that were read before: very long lists of tiny rows are
 * better kept in blocks.
 *
 * The database must not change on the way. [row] gets the cursor on each row in turn and returns false to stop.
 */
internal class Portions(
    private val sql: String,
    private val args: List<Any?>,
    private val query: (sql: String, args: List<Any?>) -> Cursor
) {
    private val rowsFrom = "SELECT * FROM ($sql) LIMIT ? OFFSET ?"

    fun forEach(row: (Cursor) -> Boolean) {
        if (!canBePartOfAnother.containsMatchIn(sql)) return query(sql, args).use { it.forEach(row) }
        val sizesFrom = sizes()
        var done = 0L
        var wanted = 1
        while (true) {
            val sizes =
                buildList { query(sizesFrom, args + wanted + done).use { while (it.moveToNext()) add(it.getLong(0)) } }
            val count = fitting(sizes)
            if (count == 0 || !query(rowsFrom, args + count + done).use { it.forEach(row) }) return
            done += count
            if (count == sizes.size && count < wanted) return
            wanted = (PORTION / (sizes.max() + ROW)).toInt().coerceIn(1, wanted * 4)
        }
    }

    private fun sizes(): String {
        // A cursor knows its columns before it has read anything.
        val columns = query(sql, args).use { cursor -> List(cursor.columnCount) { "c$it" } }
        val size = columns.joinToString(" + ") { "ifnull(octet_length($it), 0)" }
        return "WITH portion (${columns.joinToString()}) AS ($rowsFrom) SELECT $size FROM portion"
    }

    companion object {
        /** Bytes at a time, unless a single row is larger. Half of what SQLite may keep in its cache. */
        const val PORTION = 2L * 1024 * 1024 - 64 * 1024

        /** What a row takes even when it is empty. */
        private const val ROW = 64
        private val canBePartOfAnother = Regex("^\\s*(SELECT|WITH|VALUES)\\b", RegexOption.IGNORE_CASE)

        /** How many rows from the start go into one portion; always one if there is any. */
        fun fitting(sizes: List<Long>): Int {
            var total = 0L
            return sizes.indices.firstOrNull { i ->
                total += sizes[i] + ROW
                i > 0 && total > PORTION
            } ?: sizes.size
        }

        private fun Cursor.forEach(row: (Cursor) -> Boolean): Boolean {
            while (moveToNext()) if (!row(this)) return false
            return true
        }
    }
}
