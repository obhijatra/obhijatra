// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.Row
import io.github.obhijatra.app.sync.device.phone.Writer
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/** For what this app wrote itself. A field that a later version adds has a default, and needs no migration. */
internal val rowJson = Json {
    encodeDefaults = true
    ignoreUnknownKeys = true
}

/** A column that SQL can look for: whole numbers or text. */
internal class Column(val name: String, val whole: Boolean = false)

/** The encrypted values of a row, which stand in columns of their own and never in JSON. */
internal class Boxes<T>(
    val columns: List<String>,
    val of: (T) -> List<ByteArray?>,
    val put: (row: T, boxes: List<ByteArray?>) -> T
)

/**
 * One table and how its rows are stored: [keys] and [indexed] fields as columns that SQL can look for,
 * encrypted values as BLOBs, and all other fields as JSON in the column "plain".
 *
 * The tables are ordinary ones, not WITHOUT ROWID. Measured with SQLite 3.55 on boxes of 300 bytes to 1 MiB
 * (write-ahead log, synchronous FULL), those were slower to write and up to three times slower to read, and
 * none was smaller.
 *
 * Of a table that is [copied] there are copies in memory, which hear of every change; see LiveCopy.kt. So nobody
 * may change its rows but through here.
 */
internal class Table<T : Any>(
    val name: String,
    private val serializer: KSerializer<T>,
    private val keys: List<Column>,
    private val indexed: List<Column> = emptyList(),
    private val boxes: Boxes<T> = Boxes(emptyList(), { emptyList() }, { row, _ -> row }),
    private val copied: Boolean = false
) {
    private val columns = keys + indexed
    private val all = columns.map { it.name } + "plain" + boxes.columns
    private val select = "SELECT ${all.joinToString()} FROM $name"
    private val insert = "INSERT OR REPLACE INTO $name (${all.joinToString()}) VALUES (${all.joinToString { "?" }})"
    private val order = "ORDER BY ${keys.joinToString { it.name }}"

    fun get(tx: Reader, vararg key: Any): T? {
        require(key.size == keys.size) { "$name has ${keys.size} key columns" }
        return tx.query("$select WHERE ${beginsWith(key.size)}", *key, row = ::read).firstOrNull()
    }

    fun has(tx: Reader, vararg key: Any): Boolean = count(tx, *key) > 0

    /** The rows whose key begins with [key], in the order of their keys. */
    fun all(tx: Reader, vararg key: Any): List<T> =
        tx.query("$select WHERE ${beginsWith(key.size)} $order", *key, row = ::read)

    /** Gives every row to [work] and does not keep them: many large ones at once are too much for a small phone. */
    fun each(tx: Reader, work: (T) -> Unit) {
        // By SQLite's own number of the row, which finds the next ones without passing over those before them.
        val sql = "SELECT ${all.joinToString()}, rowid FROM $name WHERE rowid > ? ORDER BY rowid LIMIT $AT_ONCE"
        var last = Long.MIN_VALUE
        do {
            val rows = tx.query(sql, last) { row -> read(row).also { last = row.long(all.size) } }
            rows.forEach(work)
        } while (rows.size == AT_ONCE)
    }

    /** The first parts of the keys of the rows with this value in an indexed column. */
    fun keysBy(tx: Reader, column: String, value: Any): List<String> =
        tx.query("SELECT ${keys.first().name} FROM $name WHERE ${known(column)} = ?", value) { it.text(0) }

    /** The rows with this value in an indexed column. */
    fun by(tx: Reader, column: String, value: Any): List<T> =
        tx.query("$select WHERE ${known(column)} = ? $order", value, row = ::read)

    /** How many rows have a key that begins with [key]. */
    fun count(tx: Reader, vararg key: Any): Long =
        tx.query("SELECT count(*) FROM $name WHERE ${beginsWith(key.size)}", *key) { it.long(0) }.single()

    fun countBy(tx: Reader, column: String, value: Any): Long =
        tx.query("SELECT count(*) FROM $name WHERE ${known(column)} = ?", value) { it.long(0) }.single()

    /** Puts a row in place of the one with the same key, if there is one. */
    fun put(tx: Writer, row: T) {
        val fields = rowJson.encodeToJsonElement(serializer, row).jsonObject
        val values = columns.map<Column, Any> {
            val value = fields.getValue(it.name).jsonPrimitive.content
            if (it.whole) value.toLong() else value
        }
        val plain = JsonObject(fields - columns.map { it.name }.toSet()).toString()
        tx.execute(insert, *values.toTypedArray(), plain, *boxes.of(row).toTypedArray())
        edits(tx)?.note(this, keyOf(*values.take(keys.size).toTypedArray()), row)
    }

    /** Deletes the rows whose key begins with [key]. */
    fun delete(tx: Writer, vararg key: Any): Int {
        require(key.isNotEmpty()) { "see clear()" }
        val deleted = tx.execute("DELETE FROM $name WHERE ${beginsWith(key.size)}", *key)
        if (key.size == keys.size) edits(tx)?.note(this, keyOf(*key), null) else noteDeleted(tx, deleted)
        return deleted
    }

    /** Deletes the rows that have less than [value] in an indexed column of whole numbers. */
    fun deleteBelow(tx: Writer, column: String, value: Long) =
        noteDeleted(tx, tx.execute("DELETE FROM $name WHERE ${known(column)} < ?", value))

    fun clear(tx: Writer) = noteDeleted(tx, tx.execute("DELETE FROM $name"))

    /** What names a row in [Edits]. */
    fun keyOf(vararg key: Any): String = key.joinToString("|")

    private fun edits(tx: Writer): Edits? = if (copied) (tx as? NotedWriter)?.edits else null

    private fun noteDeleted(tx: Writer, rows: Int) {
        if (rows > 0) edits(tx)?.noteUnknown(this)
    }

    private fun beginsWith(parts: Int): String {
        require(parts <= keys.size) { "$name has ${keys.size} key columns" }
        return if (parts == 0) "1" else keys.take(parts).joinToString(" AND ") { "${it.name} = ?" }
    }

    private fun known(column: String): String = column.also { require(columns.any { c -> c.name == it }) }

    private fun read(row: Row): T {
        val fields = LinkedHashMap<String, JsonElement>()
        fields += rowJson.parseToJsonElement(row.text(columns.size)).jsonObject
        columns.forEachIndexed { i, c ->
            fields[c.name] = if (c.whole) JsonPrimitive(row.long(i)) else JsonPrimitive(row.text(i))
        }
        val value = rowJson.decodeFromJsonElement(serializer, JsonObject(fields))
        val first = columns.size + 1
        return boxes.put(
            value,
            boxes.columns.indices.map { if (row.isNull(first + it)) null else row.blob(first + it) }
        )
    }

    private companion object {
        /** So many rows are in memory at a time; the largest are packages with 2 or 3 KiB each. */
        const val AT_ONCE = 200
    }
}

/**
 * Bytes that are too many for a table with JSON: pieces of files. They are always taken one by one.
 * The last key column is the number of the piece.
 */
internal class Pieces(private val name: String, private vararg val keys: String) {
    private val whole = keys.joinToString(" AND ") { "$it = ?" }

    fun get(tx: Reader, vararg key: Any): ByteArray? {
        require(key.size == keys.size)
        return tx.query("SELECT box FROM $name WHERE $whole", *key) { it.blob(0) }.firstOrNull()
    }

    fun put(tx: Writer, vararg key: Any, box: ByteArray) {
        require(key.size == keys.size)
        val places = List(keys.size + 1) { "?" }.joinToString()
        tx.execute("INSERT OR REPLACE INTO $name (${keys.joinToString()}, box) VALUES ($places)", *key, box)
    }

    /** Deletes the pieces whose key begins with [key]: with one part, every piece of one file. */
    fun delete(tx: Writer, vararg key: Any): Int {
        require(key.size in 1..keys.size)
        return tx.execute("DELETE FROM $name WHERE ${keys.take(key.size).joinToString(" AND ") { "$it = ?" }}", *key)
    }

    fun clear(tx: Writer) {
        tx.execute("DELETE FROM $name")
    }

    /** The files of which there is any piece. */
    fun files(tx: Reader): List<String> = tx.query("SELECT DISTINCT ${keys.first()} FROM $name") { it.text(0) }

    /** The keys of the pieces of one file, without its name, in order. */
    fun of(tx: Reader, file: String): List<List<Long>> {
        val rest = keys.drop(1)
        val list = rest.joinToString()
        return tx.query("SELECT $list FROM $name WHERE ${keys.first()} = ? ORDER BY $list", file) { row ->
            rest.indices.map(row::long)
        }
    }
}
