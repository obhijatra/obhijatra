// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import androidx.compose.runtime.Stable
import io.github.obhijatra.app.engine.api.AskedQuestion
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.feature.formentry.Correction
import io.github.obhijatra.app.feature.formentry.FillState
import io.github.obhijatra.app.feature.formentry.unsupported
import io.github.obhijatra.app.feature.work.FormName
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancel
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** How far a form has come that somebody wants to fill in. */
sealed interface FillStage {
    data object Opening : FillStage

    /** It cannot be filled in now. */
    data class Refused(
        val why: Refusal,
        val isBusy: Boolean = false,
        /** What came of asking the server; null as long as nothing went wrong with it. */
        val problem: DeviceError.Code? = null
    ) : FillStage

    /** The form asks for something that the app cannot do yet, and that may be left out. */
    data class Warned(val questions: List<AskedQuestion>) : FillStage

    @Stable
    class Open(
        val form: FillState,
        val name: FormName,
        /** What the record has been called in lists until now, or "". */
        val title: String,
        val isCorrection: Boolean,
        /** Not even the server can read it. */
        val isSealed: Boolean,
        /** It goes only when the person presses "Send now". */
        val isByHand: Boolean,
        val swipes: Boolean
    ) : FillStage

    /** The record that was filled in here is finished, and the person has come back since. */
    data class Finished(
        val form: String,
        /** Null when the phone does not have the form any more. */
        val name: FormName?,
        val isCorrection: Boolean,
        val isByHand: Boolean,
        /** Null once the server has it and no copy is kept on this phone. */
        val record: RecordSummary?
    ) : FillStage
}

sealed interface Refusal {
    /** A code for `errorWords`. */
    data class Told(
        val code: DeviceError.Code,
        /** Bytes that the form still needs if a large file is among them, and else 0. */
        val largeMissing: Long = 0
    ) : Refusal

    /** The form or the record cannot be read. */
    data class Unreadable(val problem: FormException) : Refusal

    /** It insists on an answer that the app cannot take yet. */
    data class NotYet(val questions: List<AskedQuestion>) : Refusal
}

/**
 * Opens a form for a new record, a draft or a correction, keeps every answer, and finishes the record. [FillScreen]
 * shows it.
 *
 * @param scope lives as long as this place in the app: turning the phone does not end it, leaving and locking do.
 *   Everything here runs on the main thread.
 * @param mark names this place. It is the same after the app was locked or ended by Android and the place is shown
 *   again, and another one each time somebody opens a form. With it the person finds what they had begun.
 */
@Stable
class FillHolder(
    private val engine: SyncEngine,
    scope: CoroutineScope,
    private val host: FormsHost,
    private var task: Task,
    mark: String,
    private val forms: FormEngine
) {
    private val vault = engine.vault
    private val visits = Visits(vault, mark)
    private val scope =
        CoroutineScope(scope.coroutineContext + Dispatchers.Main.immediate + SupervisorJob(scope.coroutineContext.job))
    private val stages = MutableStateFlow<FillStage>(FillStage.Opening)
    val stage: StateFlow<FillStage> = stages.asStateFlow()

    /** There is no connection now, so a finished record has to wait. */
    val isOffline: Flow<Boolean> = engine.state.map { it.connection == Connection.OFFLINE }.distinctUntilChanged()

    /** Large files wait for Wi-Fi now, and there is none. */
    val holdsLargeFiles: Flow<Boolean> = engine.state.map { it.holdsLargeFiles }.distinctUntilChanged()

    /** The record that is open, and everything that ends with it. */
    private var filling: Filling? = null
    private var running: Job? = null

    /** The questions about which the person has said that they go on without them. */
    private var isWarned = false

    init {
        open()
        this.scope.launch { watch() }
    }

    // ---- What a person can do ----

    fun retry() {
        stages.value = FillStage.Opening
        open()
    }

    /**
     * Fetches what is missing, for a form that is not here in full. When it has come, the form opens.
     *
     * @param overMobileData the person has agreed to that, for this once.
     */
    fun fetch(overMobileData: Boolean = false) {
        val refused = stages.value as? FillStage.Refused ?: return
        if (refused.isBusy) return
        stages.value = refused.copy(isBusy = true, problem = null)
        scope.launch {
            val error = engine.sendNow(overMobileData).error
            (stages.value as? FillStage.Refused)?.let { stages.value = it.copy(isBusy = false, problem = error) }
        }
    }

    /** Goes on without the questions that the app cannot ask yet. */
    fun goOn() {
        isWarned = true
        open(read = filling)
    }

    /** One more record of the same form. */
    fun another() {
        val done = filling
        val form = done?.plan?.form ?: (stages.value as? FillStage.Finished)?.form ?: return
        filling = null
        stages.value = FillStage.Opening
        task = Task.New(form)
        open(read = done, isAgain = true)
    }

    fun back() = host.back()

    fun toForms() = host.toForms()

    fun newVersion() = host.newVersion()

    fun compareKeys() {
        (task as? Task.New)?.let { host.compareKeys(it.form) }
    }

    /**
     * Stores everything, also what is only half typed. False when that did not work. Leaving a form through its own
     * buttons does this already; the app calls it before it leads the person elsewhere by itself.
     */
    suspend fun keep(): Boolean = withContext(Dispatchers.Main.immediate) {
        (stages.value as? FillStage.Open)?.form?.keep() ?: true
    }

    // ---- Opening ----

    /**
     * @param read the form as it was read a moment ago.
     * @param isAgain the record before this one is over.
     */
    private fun open(read: Filling? = null, isAgain: Boolean = false) {
        val before = running
        running = scope.launch {
            // What was open here lets go of its draft first.
            before?.cancelAndJoin()
            try {
                if (isAgain) visits.again((task as Task.New).form)
                task = when (val found = visits.now(task)) {
                    is Found.ToFillIn -> found.task

                    is Found.Finished -> {
                        stages.value = found.shown()
                        return@launch
                    }
                }
                val next = Filling.open(engine, host, visits, task, forms, read)
                filling = next
                next.use { fill(it) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: FormException) {
                refuse(Refusal.Unreadable(e))
            } catch (e: Exception) { // Whatever it is, the person must learn that the form does not open.
                // Whoever locked the app sees the lock, and nothing of this any more.
                if (!e.isCode(DeviceError.Code.LOCKED)) refuse(told(e.deviceCode))
            }
        }
    }

    private suspend fun Found.Finished.shown(): FillStage {
        val known = vault.library.form(form)
        return FillStage.Finished(form, known?.called, isCorrection, known.isByHand, record)
    }

    private suspend fun told(code: DeviceError.Code): Refusal {
        val form = (task as? Task.New)?.form.takeIf { code == DeviceError.Code.FORM_NOT_READY }
        val large = try {
            form?.let { vault.library.form(it) }?.takeIf { it.lacksLargeFile }?.missing ?: 0
        } catch (_: DeviceError) {
            0
        }
        return Refusal.Told(code, large)
    }

    private fun refuse(why: Refusal) {
        val isBusy = (stages.value as? FillStage.Refused)?.isBusy == true
        stages.value = FillStage.Refused(why, isBusy)
    }

    /** Shows the form and keeps it safe until the person is done or the app locks. */
    private suspend fun fill(it: Filling) {
        val plan = it.plan
        if (plan.isNew && !canAsk(it)) return
        // What the form still has to do ends with it.
        val own = CoroutineScope(currentCoroutineContext() + SupervisorJob(currentCoroutineContext().job))
        val language = if (plan.options.draft?.language != null) null else languageOf(it)
        val correction = plan.request.takeIf { note -> note.isNotEmpty() }?.let { note -> Correction(note) }
        val form =
            FillState.open(it.definition, it, own, plan.options.copy(language = language), correction, plan.arrived)
        val undo = vault.beforeLock { withContext(Dispatchers.Main.immediate) { form.keep() } }
        val memory = host.whenShortOfMemory(form::forgetPictures)
        try {
            val swipes = vault.library.setting(SWIPE) == true.toString()
            val name = plan.name ?: FormName(it.definition.title)
            stages.value =
                FillStage.Open(form, name, plan.title, plan.isCorrection, plan.isSealed, plan.isByHand, swipes)
            awaitCancellation()
        } finally {
            undo.close()
            memory.close()
            form.close()
            own.cancel()
        }
    }

    private suspend fun languageOf(it: Filling): String? = vault.languageFor(it.plan.form)
        ?: it.definition.languageLike(host.words().resources.configuration.locales[0])

    /** Whatever this app cannot ask yet is said before the first question. False when the form has to wait for that. */
    private suspend fun canAsk(it: Filling): Boolean {
        val missing = unsupported(it.definition)
        if (missing.isEmpty()) return true
        if (missing.any(AskedQuestion::alwaysRequired)) {
            refuse(Refusal.NotYet(missing))
            return false
        }
        val said = "$WARNED|${it.plan.form}"
        // Once for each version: some people fill in the same form forty times a day.
        if (isWarned) vault.library.setSetting(said, it.plan.version)
        val isKnown = vault.library.setting(said) == it.plan.version
        if (!isKnown) stages.value = FillStage.Warned(missing)
        return isKnown
    }

    /** What keeps a form closed may change while the person looks at it: a download, the office, a new version. */
    private suspend fun watch() = vault.news.collect { topics ->
        val refused = stages.value as? FillStage.Refused ?: return@collect
        val why = (refused.why as? Refusal.Told)?.code
        if (why in PASSING && topics.any { it in WATCHED }) open()
    }

    private companion object {
        const val SWIPE = "swipe"
        const val WARNED = "warned"
        val WATCHED = setOf(Topic.FORMS, Topic.SETTINGS)
        val PASSING = setOf(
            DeviceError.Code.FORM_NOT_READY,
            DeviceError.Code.FORM_CLOSED,
            DeviceError.Code.UPDATE_NEEDED,
            DeviceError.Code.KEYS_NOT_ACCEPTED,
            DeviceError.Code.NOT_FOUND
        )
    }
}
