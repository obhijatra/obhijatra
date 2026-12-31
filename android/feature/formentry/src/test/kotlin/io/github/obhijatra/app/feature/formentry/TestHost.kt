// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.FinishedRecord
import java.io.IOException
import java.io.InputStream
import java.util.concurrent.CountDownLatch
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** The app around a form, in memory. */
internal class TestHost(private val formFiles: Map<String, ByteArray> = emptyMap()) : FillHost {
    val files = mutableMapOf<String, ByteArray>()
    val drafts = mutableListOf<Draft>()

    /** What was asked for that changes what is kept, in this order. */
    val steps = mutableListOf<String>()
    var finished: FinishedRecord? = null
    var hasLeft = false
    var isDiscarded = false
    val languages = mutableListOf<String>()

    /** Thrown by whatever is asked for next. */
    var failure: Exception? = null
    var agrees = true

    /** Storing a finished record goes on until this is done. */
    var storing: CompletableDeferred<Unit>? = null

    /** Storing a file goes on until this is done. */
    var keeping: CompletableDeferred<Unit>? = null

    /** Reading a file of the form goes on until this is open. */
    var reading: CountDownLatch? = null

    /** The store has been locked: files cannot be read. */
    var isLocked = false

    override fun formFile(name: String): InputStream? {
        reading?.await()
        return formFiles[name]?.inputStream()
    }

    override suspend fun openFile(file: AnswerFile): InputStream? {
        if (isLocked) throw IOException("locked")
        return files[file.name]?.inputStream()
    }

    override suspend fun keepFile(file: NewFile, draft: Draft): Long {
        fail()
        drafts += draft
        // As in the app, where the store works on another thread.
        keeping?.let { withContext(Dispatchers.IO) { it.await() } }
        val bytes = file.content().use { it.readBytes() }
        files[file.name] = bytes
        steps += "keep ${files.size} for ${file.question}"
        return bytes.size.toLong()
    }

    override suspend fun dropFile(name: String) {
        files -= name
        steps += "drop"
    }

    override suspend fun saveDraft(draft: Draft) {
        fail()
        drafts += draft
        steps += "save ${draft.files.size}"
    }

    override suspend fun discard() {
        fail()
        isDiscarded = true
    }

    override suspend fun finish(record: FinishedRecord): Boolean {
        fail()
        storing?.await()
        if (agrees) finished = record
        return agrees
    }

    override fun leave() {
        hasLeft = true
    }

    override fun languageChosen(name: String) {
        languages += name
    }

    private fun fail() = failure?.let {
        failure = null
        throw it
    }
}
