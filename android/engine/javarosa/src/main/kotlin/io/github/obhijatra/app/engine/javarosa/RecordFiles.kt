// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FileOrigin
import java.security.SecureRandom

/** The files of one record, by name. The app keeps the files themselves. */
internal class RecordFiles(given: List<AnswerFile>, private val now: () -> Long) {
    /** By lower-case name, because two names may not differ by case alone: not every place that files go to can tell. */
    private val files = given.filter { it.origin == FileOrigin.RECORD }.associateByTo(HashMap()) { it.name.lowercase() }

    fun put(file: AnswerFile) {
        if (file.origin == FileOrigin.RECORD) files[file.name.lowercase()] = file
    }

    /** What the record names: a file of this record, a picture of the form or a file that is not here. */
    fun find(name: String): AnswerFile? = when {
        name.isEmpty() -> null
        isOfForm(name) -> fileName(name).let { AnswerFile(it, typeOf(it), 0, FileOrigin.FORM) }
        else -> own(name) ?: AnswerFile(name, typeOf(name), 0, FileOrigin.ELSEWHERE)
    }

    fun own(name: String): AnswerFile? = files[name.lowercase()]

    /**
     * The names are made here: those of the phone's camera can repeat, and can tell too much. May be called from any
     * thread; it does not look at the files there are, and with 64 random bits it need not.
     */
    fun newName(type: String, originalName: String?): String {
        val extension = EXTENSIONS[type.substringBefore(';').trim().lowercase()]
            ?: originalName?.let { GIVEN.find(it)?.groupValues?.get(1)?.lowercase() }
            ?: "bin"
        val bytes = ByteArray(RANDOM_BYTES).also(RANDOM::nextBytes)
        return "${now()}-${java.math.BigInteger(1, bytes).toString(Character.MAX_RADIX)}.$extension"
    }

    companion object {
        private const val RANDOM_BYTES = 8
        private const val MOST_CHARACTERS = 200
        private val RANDOM = SecureRandom()
        private val GIVEN = Regex("""\.([A-Za-z0-9]{1,8})$""")
        private val UNSAFE = Regex("""^\.|[/\\\u0000-\u001F\u007F-\u009F]""")
        private val EXTENSIONS = mapOf(
            "image/jpeg" to "jpg",
            "image/png" to "png",
            "image/webp" to "webp",
            "image/gif" to "gif",
            "image/heic" to "heic",
            "image/avif" to "avif",
            "image/svg+xml" to "svg",
            "audio/mpeg" to "mp3",
            "audio/mp4" to "m4a",
            "audio/ogg" to "ogg",
            "audio/wav" to "wav",
            "audio/webm" to "weba",
            "audio/aac" to "aac",
            "audio/amr" to "amr",
            "video/mp4" to "mp4",
            "video/webm" to "webm",
            "video/quicktime" to "mov",
            "video/3gpp" to "3gp",
            "application/pdf" to "pdf",
            "text/csv" to "csv",
            "text/plain" to "txt"
        )
        private val TYPES = EXTENSIONS.entries.associate { (type, extension) -> extension to type }

        fun isOfForm(name: String): Boolean = name.startsWith("jr://")

        /** The rule for file names in a record: contracts/crypto-v1.md, section 3. */
        fun isSafe(name: String): Boolean = name.length in 1..MOST_CHARACTERS && !UNSAFE.containsMatchIn(name)

        private fun typeOf(name: String): String =
            TYPES[name.substringAfterLast('.', "").lowercase()] ?: "application/octet-stream"
    }
}
