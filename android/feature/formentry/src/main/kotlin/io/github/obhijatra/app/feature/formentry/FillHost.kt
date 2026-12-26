// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.FinishedRecord
import java.io.InputStream

/** Where the screens of a form get its files, and those of the record. */
interface RecordFiles {
    /**
     * Opens a file that came with the form, or gives null when there is none. The name comes from the form: look
     * it up among the form's own files and never use it as a path. Called on a thread that may wait.
     */
    fun formFile(name: String): InputStream?

    /**
     * Opens a file of this record, kept earlier under [AnswerFile.name]. Null when it is not on this phone. Called
     * on the main thread, which must not be held up.
     */
    suspend fun openFile(file: AnswerFile): InputStream?
}

/** A photo, recording or other file on its way into the record, as the answer to a question. */
class NewFile(
    /** What it is called in the record. Every file of a record has a name of its own. */
    val name: String,
    val type: String,
    /** The path of its question, such as `/data/hh[2]/photo`. */
    val question: String,
    /** May be opened more than once, and only on a thread that may wait. */
    val content: () -> InputStream
)

/** A file that was kept while the app ended before a draft could name it; see [FillHost.keepFile]. */
data class ArrivedFile(val question: String, val file: AnswerFile)

/**
 * What the screens of a form need from the app around them. They know neither the store nor the server.
 *
 * All functions here are called on the main thread and must not hold it up. Whatever they throw is
 * shown to the person as "this did not work", with the words of a [HostProblem] if it is one.
 */
interface FillHost : RecordFiles {
    /** The largest file that an answer may be, in bytes. */
    val maxFileBytes: Long get() = MOST_FILE_BYTES

    /** Whether a photo may keep the place where it was taken when its question asks for that. */
    val mayKeepPhotoPlace: Boolean get() = true

    /**
     * Keeps a file of this record, encrypted, and gives its size. Nothing may be left of a file that could not be
     * kept whole.
     *
     * [draft] is the record as it stands, without the file. It has to be kept first, together with the name and the
     * question of the file: should the app end before the next [saveDraft], the file finds its question again when
     * the record is opened with it as [ArrivedFile].
     */
    suspend fun keepFile(file: NewFile, draft: Draft): Long

    /** No answer needs this file any more, and the draft without it has been saved. */
    suspend fun dropFile(name: String)

    /** Keeps the draft. It has been kept only once this returns: the screens then say "saved". */
    suspend fun saveDraft(draft: Draft)

    /** Deletes the draft and all its files. [leave] follows. */
    suspend fun discard()

    /**
     * Takes the finished record: locks and stores it. The form ends only once this returns true; false means that
     * the person has thought better of it, and the form goes on.
     */
    suspend fun finish(record: FinishedRecord): Boolean

    /** The person is done here. Everything that should be kept has been. */
    fun leave()

    /**
     * Answers come onto the screen, or leave it: the moment to keep it out of screenshots and out of the list of
     * recent apps, where the project asks for that.
     */
    fun answersOnScreen(shown: Boolean) {}

    /** The person has chosen another language of the form, which the next record may begin in. */
    fun languageChosen(name: String) {}

    companion object {
        /** The server takes files below 500 MiB. */
        const val MOST_FILE_BYTES = 499L * 1024 * 1024
    }
}

/** Something that went wrong in the app around the form. The person reads the words for [code], as `errorWords` gives them. */
class HostProblem(val code: String, cause: Throwable? = null) : Exception(code, cause)

/** A record that came back to be changed. */
data class Correction(
    /** What the office wrote. */
    val note: String,
    /** Who wrote it. */
    val by: String? = null,
    /** Paths or fields of the questions it is about. With none the person goes through the whole form. */
    val questions: List<String> = emptyList()
) {
    /** Without the words, which must not end up in a log. */
    override fun toString(): String = "Correction(${questions.size} questions)"
}
