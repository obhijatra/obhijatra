// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.net.URLDecoder
import java.net.URLEncoder
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardCopyOption.ATOMIC_MOVE
import java.nio.file.StandardOpenOption.READ
import java.security.SecureRandom

/**
 * Where the databases lie, each with its encrypted key next to it. The app may die between any two steps:
 *
 * - A key has reached the disk before its database is made. So a key without a database is an empty
 *   database, and a database without a key is damage that is reported, never repaired by starting afresh.
 * - Deleting begins by renaming the key. From then on the database counts as deleted, and what is left of
 *   it is cleared away the next time somebody asks for that name, or for all names.
 *
 * File operations throw IOException.
 */
internal class DatabaseFiles(private val folder: File, private val wrap: KeyWrap) {
    fun database(name: String): File = file(name, DATABASE)

    /** The key of the database, a new one if there is no such database yet. The caller overwrites it after use. */
    fun key(name: String): ByteArray {
        if (file(name, DELETED).exists()) clear(name)
        val stored = file(name, KEY)
        val key = if (stored.exists()) wrap.unwrap(name, stored.readBytes()) else null
        return key ?: if (holdsData(name)) throw PhoneFault(PhoneFault.Code.STORAGE_UNAVAILABLE) else newKey(name)
    }

    fun delete(name: String) {
        val stored = file(name, KEY)
        if (stored.exists()) {
            move(stored, file(name, DELETED))
            sync(folder)
        }
        clear(name)
    }

    /**
     * Those that are there. What is left of deleted ones goes now: the app asks for all names at its start, but never
     * again for that of a store whose person has gone.
     */
    fun names(): Set<String> {
        val deleted = named(DELETED)
        for (name in deleted) {
            try {
                clear(name)
            } catch (_: IOException) {
                // The next time, then.
            } catch (_: PhoneFault) {
                // The same: the key store fails now and then.
            }
        }
        return named(DATABASE) - deleted
    }

    private fun named(ending: String): Set<String> = folder.list().orEmpty().filter { it.endsWith(ending) }
        .map { URLDecoder.decode(it.removeSuffix(ending), UTF_8) }
        .toSet()

    private fun holdsData(name: String) = file(name, DATABASE).length() > 0 || file(name, "$DATABASE-wal").length() > 0

    private fun newKey(name: String): ByteArray {
        if (folder.mkdirs()) folder.parentFile?.let(::sync)
        val key = ByteArray(KEY_BYTES).also(SecureRandom()::nextBytes)
        val unfinished = file(name, "$KEY.new")
        FileOutputStream(unfinished).use {
            it.write(wrap.wrap(name, key))
            it.fd.sync()
        }
        move(unfinished, file(name, KEY))
        sync(folder)
        return key
    }

    private fun clear(name: String) {
        for (ending in listOf("", "-wal", "-shm", "-journal")) {
            Files.deleteIfExists(file(name, "$DATABASE$ending").toPath())
        }
        wrap.delete(name)
        Files.deleteIfExists(file(name, DELETED).toPath())
    }

    private fun file(name: String, ending: String) = File(folder, URLEncoder.encode(name, UTF_8) + ending)

    private fun move(from: File, to: File) {
        Files.move(from.toPath(), to.toPath(), ATOMIC_MOVE)
    }

    /** A new name in a folder survives a power cut only once the folder itself has reached the disk. */
    private fun sync(folder: File) = FileChannel.open(folder.toPath(), READ).use { it.force(true) }

    private companion object {
        const val DATABASE = ".db"
        const val KEY = ".key"
        const val DELETED = ".deleted"
        const val KEY_BYTES = 32
        const val UTF_8 = "UTF-8"
    }
}
