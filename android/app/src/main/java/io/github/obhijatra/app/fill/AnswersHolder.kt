// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import androidx.compose.runtime.Stable
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.feature.formentry.RecordReader
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.isCode
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** How far the answers of a record have come that somebody wants to read. */
sealed interface AnswersStage {
    data object Opening : AnswersStage

    data class Refused(val why: Refusal) : AnswersStage

    @Stable
    class Open(
        val reader: RecordReader,
        val form: String,
        /** What the record is called in lists. */
        val title: String,
        /** What the office wrote about it, or "". */
        val note: String,
        /** The office wants a correction, and there is none yet. */
        val isAsked: Boolean
    ) : AnswersStage
}

/**
 * Opens the answers of a finished record to be read. They do not change any more, so they are read once.
 *
 * @param scope as for [FillHolder].
 */
@Stable
class AnswersHolder(
    engine: SyncEngine,
    private val scope: CoroutineScope,
    private val host: FormsHost,
    private val record: String,
    private val forms: FormEngine = FormEngine.find()
) {
    private val vault = engine.vault
    private val stages = MutableStateFlow<AnswersStage>(AnswersStage.Opening)
    val stage: StateFlow<AnswersStage> = stages.asStateFlow()
    private var running: Job? = null

    init {
        retry()
    }

    fun retry() {
        val before = running
        stages.value = AnswersStage.Opening
        running = scope.launch(Dispatchers.Main.immediate) {
            before?.cancelAndJoin()
            try {
                open()
            } catch (e: CancellationException) {
                throw e
            } catch (e: FormException) {
                stages.value = AnswersStage.Refused(Refusal.Unreadable(e))
            } catch (e: Exception) { // Whatever it is, the person must learn that there is nothing to read.
                if (!e.isCode(DeviceError.Code.LOCKED)) {
                    stages.value = AnswersStage.Refused(Refusal.Told(e.deviceCode))
                }
            }
        }
    }

    fun back() = host.back()

    fun answersOnScreen(shown: Boolean) = host.answersOnScreen(shown)

    private suspend fun open() {
        val (answers, summary) = vault.records.open(record)
        val files = StoredFiles(vault, summary.version) { record }
        val definition = forms.load(vault, summary.version, files)
        val language = vault.languageFor(summary.form)
            ?: definition.languageLike(host.words().resources.configuration.locales[0])
        val saved = SavedRecord(answers.xml, vault.answerFiles(record))
        RecordReader.open(definition, saved, files, scope, language).use { reader ->
            stages.value = AnswersStage.Open(
                reader,
                definition.title,
                summary.title,
                summary.note,
                isAsked = summary.review == "has_issues" && summary.correctedBy.isEmpty()
            )
            awaitCancellation()
        }
    }
}
