// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

/** The databases of this app on this phone. Each is one encrypted file. */
interface Databases {
    /**
     * Opens a database, and makes it when it is not there. The key of the file comes from the phone's key
     * store and needs no PIN: records can be sent while the store is locked. What only the person may read
     * is encrypted once more, value by value, before it gets here.
     */
    fun open(name: String): Database

    /** Deletes the file and its key for good. */
    fun delete(name: String)

    fun names(): Set<String>
}

/**
 * One SQLite database. Transactions run one after the other on a thread of their own. Everything in a
 * transaction is stored, or nothing: when [work] throws, or the app dies, the database is as before.
 * Writing while a query or scan is still handing out rows throws IllegalStateException.
 *
 * Faults come out as [PhoneFault]; the store turns them into its own errors.
 */
interface Database {
    suspend fun <T> read(work: (Reader) -> T): T

    /** Returns when the data has reached the disk. */
    suspend fun <T> write(work: (Writer) -> T): T

    suspend fun close()
}

/** Usable only inside the transaction that it was given to. */
interface Reader {
    /** Arguments and columns may be Long, Int, Double, String, ByteArray, Boolean (as 0 or 1) or null. */
    fun <T> query(sql: String, vararg args: Any?, row: (Row) -> T): List<T>

    /** Goes through the rows one by one without keeping them, until [row] returns false. */
    fun scan(sql: String, vararg args: Any?, row: (Row) -> Boolean)
}

interface Writer : Reader {
    /** Returns the number of rows that were changed. */
    fun execute(sql: String, vararg args: Any?): Int
}

/** One row of a result; columns are counted from 0. */
interface Row {
    fun isNull(column: Int): Boolean

    fun long(column: Int): Long

    fun double(column: Int): Double

    fun text(column: Int): String

    fun blob(column: Int): ByteArray
}
