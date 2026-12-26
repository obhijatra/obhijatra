// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FinishedRecord
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext
import org.json.JSONException
import org.json.JSONObject

/** Under this name the answers are kept with which a form can begin its next record. */
internal fun lastOf(form: String) = "last|$form"

/**
 * Puts finished records into the outbox. A finished record says less than its draft: it lacks the answers to
 * questions that do not apply now, and where the person was. The draft has to be overwritten with it to be sealed,
 * so it is noted first as it was:
 *
 * 1. The draft is noted, as it is.
 * 2. The finished record is stored in its place.
 * 3. It is sealed and put into the outbox. In the same moment it stops being a draft.
 * 4. Its answers are kept for forms that begin with those of the last record.
 * 5. The note goes.
 *
 * Whatever breaks this off, [settle] sees at which step that was. Up to step 3 the draft becomes what it was, and
 * after it the rest is done.
 */
internal class Finishing(private val engine: SyncEngine) {
    private val records = engine.vault.records
    private val library = engine.vault.library

    suspend fun finish(record: String, form: String, done: FinishedRecord, title: String) {
        library.setSetting(NOTE, noteOf(record, form, records.open(record).answers))
        val failure = try {
            records.save(record, Answers(done.xml, title))
            engine.finalise(record, done.files.map(AnswerFile::name)) { _, _ -> engine.used() }
            null
        } catch (e: Throwable) {
            e
        }
        val isFinished = withContext(NonCancellable) {
            try {
                settle()
            } catch (_: DeviceError) {
                // On a full disk or in a locked store. The note is still there, for the next form that is opened.
                false
            }
        }
        // Whoever stopped waiting at the last moment is told so; everybody else sees that it worked.
        if (failure != null && (!isFinished || failure is CancellationException)) throw failure
    }

    /** Does what is left of a finishing that broke off, unless somebody else is at it. */
    suspend fun settleOld() {
        val (record) = read() ?: return
        val held = try {
            records.hold(record)
        } catch (_: DeviceError) {
            return
        }
        held.use { settle() }
    }

    /** True when the record is finished. */
    private suspend fun settle(): Boolean {
        val (record, form, before) = read() ?: return false
        val now = try {
            records.open(record)
        } catch (e: DeviceError) {
            if (e.code != DeviceError.Code.NOT_FOUND) throw e
            null
        }
        val isDraft = now?.summary?.state == RecordSummary.State.DRAFT
        if (isDraft) records.save(record, before)
        if (now != null && !isDraft) library.setSetting(lastOf(form), now.answers.xml)
        library.setSetting(NOTE, "")
        return now != null && !isDraft
    }

    private data class Note(val record: String, val form: String, val before: Answers)

    private suspend fun read(): Note? = try {
        library.setting(NOTE)?.takeIf { it.isNotEmpty() }?.let(::JSONObject)?.run {
            val place = if (isNull("place")) null else getString("place")
            Note(getString("record"), getString("form"), Answers(getString("xml"), getString("title"), place))
        }
    } catch (_: JSONException) {
        null
    }

    private fun noteOf(record: String, form: String, before: Answers): String = JSONObject()
        .put("record", record)
        .put("form", form)
        .put("xml", before.xml)
        .put("title", before.title)
        .put("place", before.place)
        .toString()

    private companion object {
        const val NOTE = "finishing"
    }
}
