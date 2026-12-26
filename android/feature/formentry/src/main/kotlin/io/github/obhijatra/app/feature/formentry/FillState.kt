// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FinishedRecord
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.GeoPoint
import io.github.obhijatra.app.engine.api.Move
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.OutlineItem
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.RepeatRef
import io.github.obhijatra.app.engine.api.Screen
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * One form while it is being filled in: where the person is, what has been typed and what has been saved.
 *
 * It outlives the screen. Keep it where turning the phone does not reach it, such as in a ViewModel, show it with
 * [FormFiller], and [close] it when the form is gone. Everything here belongs to the main thread; the engine works
 * elsewhere.
 */
@Stable
class FillState internal constructor(
    val definition: FormDefinition,
    internal val session: FormSession,
    internal val host: FillHost,
    /** What the office asked for, when the record came back to be changed. */
    val correction: Correction?,
    private val scope: CoroutineScope,
    isDraft: Boolean,
    private val sections: Int,
    first: Screen
) : AutoCloseable {
    internal val answers = Answers(this)
    internal val entries = Entries(this)
    internal val gallery = Gallery(host, scope)
    internal val searches = Searches()

    /** Files kept since the form was opened, and those of its draft: what no answer uses is dropped after a save. */
    internal val files = HashSet<String>()
    private val counts = EntryCounts { repeat -> (session.node(repeat) as? RepeatNode)?.entries?.size ?: 0 }
    internal val save = Autosave(scope, ::write)

    private val turns = Turns(scope) { answers.commitAll() }

    /** Whether there is anything worth keeping: a form that was only looked into leaves no draft behind. */
    private var isTouched by mutableStateOf(isDraft)

    internal var view by mutableStateOf(View(Stand.PAGE, first))
        private set
    internal var arrival by mutableStateOf(Arrival(At.Top))
        private set

    internal val isMoving: Boolean get() = turns.isMoving
    internal val isBusy: Boolean get() = turns.isBusy
    internal var trouble: Trouble? by turns::trouble

    /** Next was refused on this page. */
    internal var isRefused by mutableStateOf(false)
        private set
    internal var cover by mutableStateOf<Cover?>(null)
    internal var adding by mutableStateOf<RepeatRef?>(null)
        private set
    internal var review by mutableStateOf<Review?>(null)
        private set
    internal var request by mutableStateOf<Request?>(null)
        private set
    internal var isFinishing by mutableStateOf(false)
        private set
    internal var isDiscarding by mutableStateOf(false)
        private set
    internal var finishFailure by mutableStateOf<Exception?>(null)
        private set

    /** The record once it has been finished. */
    var finished by mutableStateOf<FinishedRecord?>(null)
        private set

    /** What the form calls this record, once its answers say so. */
    var recordName by mutableStateOf<String?>(null)
        private set

    /** In a correction: looking only at what the office asked about, and not going through the whole form. */
    internal var isAnswering by mutableStateOf(correction?.questions.orEmpty().isNotEmpty())
        private set

    /** Whether something would be lost if the app threw this away now. */
    val hasAnswers: Boolean get() = isTouched && finished == null

    internal val needsPlace: Boolean get() = view.stand == Stand.PAGE && view.screen.wantsPlace

    internal suspend fun begin() {
        entries.preload(view.screen)
        if (isTouched) recordName = nameOfRecord(session.save().xml)
        if (isAnswering) showRequest() else arrive(view.screen)
    }

    internal fun turn(work: suspend () -> Unit) = turns.turn(work)

    private fun move(work: suspend () -> Unit): Boolean = finished == null && turns.move(work)

    // ---- What the engine shows ----

    /** The same place, with whatever has changed on it. */
    internal suspend fun update(screen: Screen) {
        entries.preload(screen)
        view = view.copy(screen = screen)
    }

    internal fun questionNow(id: NodeId): QuestionNode? = view.screen.page?.let { page ->
        page.questions.find { it.id == id }
    }

    internal fun changed() {
        isTouched = true
        save.soon()
    }

    private suspend fun arrive(screen: Screen, at: At = At.Top, isForward: Boolean = true) {
        entries.preload(screen)
        val page = screen.page
        (page?.node as? RepeatNode)?.let { counts.learn(it.id, it.entries.size) }
        val spot = page?.let { spotOf(it, sections, counts) } ?: Spot()
        if (page == null) review = reviewOf(session, answers)
        isRefused = false
        cover = null
        view = View(if (page == null) Stand.END else Stand.PAGE, screen, spot)
        arrival = Arrival(at, isForward)
        val questions = page?.questions.orEmpty()
        answers.arrive(questions.firstOrNull()?.id)
        answers.forgetFields(except = questions.mapTo(HashSet()) { it.id })
        searches.forget()
        if (isTouched) save.soon()
    }

    /** Sends the focus somewhere on this page. */
    internal fun look(at: At) {
        arrival = Arrival(at)
    }

    /** Back from what covered the form, to the question it was about. */
    internal fun uncover() {
        val question = (cover as? Cover.OfQuestion)?.question
        cover = null
        look(question?.let(At::Question) ?: At.Top)
    }

    // ---- Moving ----

    internal fun next() {
        move { advance(leave = null) }
    }

    /** After a choice that leads on by itself. The person sees for a moment what was chosen. */
    internal fun goOnSoon() {
        val from = view.key
        scope.launch {
            delay(QUICK)
            if (view.key == from && !isMoving) next()
        }
    }

    private suspend fun advance(leave: NodeId?) {
        val page = view.page ?: return
        val questions = page.questions.mapTo(LinkedHashSet()) { it.id }
        if (answers.unreadAmong(questions).isNotEmpty()) {
            questions.forEach { answers.check(it) }
            return refuse()
        }
        when (val move = session.next(leave)) {
            is Move.Moved -> arrive(move.screen)

            is Move.Problems -> {
                update(move.screen)
                refuse()
            }

            is Move.AddAnother -> {
                counts.learn(move.repeat.id, move.repeat.entries)
                adding = move.repeat
            }
        }
    }

    /** Several mistakes on a page are listed above it; the way to a single one is short enough. */
    private fun refuse() {
        val wrong = view.page?.questions.orEmpty().filter { answers.faultOf(it) != null }
        isRefused = true
        arrival = Arrival(wrong.singleOrNull()?.let { At.Fault(it.id) } ?: At.Problems)
    }

    /** No checks: a mistake waits until the person comes by again, or until the end. */
    internal fun previous() {
        move {
            val screen = session.previous()
            when {
                screen != null -> arrive(screen, isForward = false)
                correction != null && request != null -> showRequest()
            }
        }
    }

    internal fun goTo(node: NodeId, at: At = At.Top) {
        move {
            val there = session.goTo(node) ?: return@move
            // Whoever comes to put a mistake right has to see what it is.
            if (at is At.Fault) answers.tell(at.id)
            arrive(if (at is At.Fault) session.check(at.id) else there, at)
        }
    }

    internal fun goToEnd() {
        move { arrive(session.goToEnd()) }
    }

    /** The question goes away and the person stays: neither yes nor no. */
    internal fun forgetAdding() {
        adding = null
    }

    internal fun answerAdding(yes: Boolean) {
        val repeat = adding ?: return
        adding = null
        if (yes) {
            entries.add(repeat.id)
        } else {
            move { advance(leave = repeat.id) }
        }
    }

    internal fun toRequest() {
        move { showRequest() }
    }

    /** From what the office asked about to the whole form. */
    internal fun browse() {
        move {
            isAnswering = false
            val first = session.pages().firstOrNull()?.id
            arrive(first?.let { session.goTo(it) } ?: session.goToEnd())
        }
    }

    private suspend fun showRequest() {
        isAnswering = true
        request = requestOf(session, correction?.questions.orEmpty(), request)
        view = View(Stand.REQUEST, session.screen())
        arrival = Arrival(At.Top, isForward = false)
    }

    /** For work that leads elsewhere; null stays here. */
    internal fun moveTo(work: suspend () -> Screen?) {
        move { work()?.let { arrive(it) } }
    }

    internal fun countAgain() = counts.forget()

    internal suspend fun outline(): List<OutlineItem> {
        turns.inTurn { answers.commitAll() }
        return session.outline()
    }

    internal fun speak(language: String) = turn {
        answers.commitAll()
        update(session.setLanguage(language))
        if (view.stand == Stand.END) review = reviewOf(session, answers)
        request?.let { request = requestOf(session, correction?.questions.orEmpty(), it) }
        host.languageChosen(language)
        arrival = Arrival(At.Top)
        if (isTouched) save.soon()
    }

    internal fun putPlace(place: GeoPoint?) = turn { update(session.putPlace(place)) }

    internal suspend fun node(id: NodeId): FormNode? = session.node(id)

    // ---- Saving, leaving and finishing ----

    private suspend fun write() {
        val kept = files.toSet()
        val draft = session.save()
        host.saveDraft(draft)
        recordName = nameOfRecord(draft.xml)
        if (entries.undo != null) return
        val used = draft.files.mapTo(HashSet()) { it.name }
        for (name in kept - used) {
            host.dropFile(name)
            files -= name
        }
    }

    /**
     * Saves everything, also what is only half typed; for when the app goes out of sight or is about to lock.
     * False when it could not be saved.
     */
    suspend fun keep(): Boolean {
        if (finished != null) return true
        turns.inTurn {
            answers.commitAll()
            answers.keepWaiting()
        }
        // Asked before saving: whoever presses again meanwhile may keep the file, but it is not in this draft yet.
        val hasFiles = answers.waitingFiles.isEmpty()
        return (!isTouched || save.now()) && hasFiles
    }

    /** As [keep], for callers that do not wait. */
    fun keepSoon() {
        scope.launch { keep() }
    }

    internal fun leave() {
        if (finished != null) return host.leave()
        scope.launch { if (keep()) host.leave() else look(At.Top) }
    }

    internal fun discard() {
        if (isDiscarding) return
        isDiscarding = true
        scope.launch {
            save.stop()
            try {
                host.discard()
                host.leave()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) { // The form is still there, so it goes on being saved.
                save.goOn()
                trouble = Trouble.of(e)
            } finally {
                isDiscarding = false
            }
        }
    }

    internal fun finish() {
        if (isFinishing || finished != null) return
        finishFailure = null
        entries.forgetUndo()
        isFinishing = true
        val hasBegun = move {
            try {
                finishNow()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) { // Whatever the app around the form could not do.
                finishFailure = e
                look(At.Top)
            } finally {
                isFinishing = false
            }
        }
        if (!hasBegun) isFinishing = false
    }

    private suspend fun finishNow() {
        answers.keepWaiting()
        if (answers.waitingFiles.isNotEmpty()) return
        val result = session.finalise()
        val ids = session.outline().mapTo(HashSet()) { it.id }
        val unread = answers.unreadAmong(ids)
        if (result !is FinaliseResult.Ready || unread.isNotEmpty()) {
            unread.forEach { answers.tell(it) }
            isAnswering = false
            return arrive(session.goToEnd(), At.Problems)
        }
        // A draft that is still being written must not arrive after the finished record.
        if (!save.now()) return
        if (!host.finish(result.record)) return
        save.stop()
        finished = result.record
        view = View(Stand.FINISHED, view.screen)
        arrival = Arrival(At.Top)
    }

    /** For a phone that is short of memory: pictures are read again when they are needed. */
    fun forgetPictures() = gallery.pictures.forget()

    /** Frees the engine's memory. */
    override fun close() {
        gallery.sounds.stop()
        session.close()
    }

    companion object {
        private const val QUICK = 250L

        /**
         * Opens a record of [definition] to be filled in or corrected.
         *
         * @param scope outlives the screen and runs on the main thread, such as a `viewModelScope`.
         * @param arrived a file that the draft does not name yet; see [FillHost.keepFile].
         * @throws FormException when the record is damaged or belongs to another form.
         */
        suspend fun open(
            definition: FormDefinition,
            host: FillHost,
            scope: CoroutineScope,
            options: SessionOptions = SessionOptions(),
            correction: Correction? = null,
            arrived: ArrivedFile? = null
        ): FillState = withContext(Dispatchers.Main.immediate) {
            val session = definition.open(options)
            val hasArrived = arrived != null && session.take(arrived)
            val isDraft = options.draft != null
            val state = FillState(
                definition,
                session,
                host,
                correction,
                scope,
                isDraft,
                sectionsOf(definition, session.pages()),
                session.screen()
            )
            if (options.mode == SessionMode.NEW) options.draft?.files?.mapTo(state.files) { it.name }
            state.begin()
            if (hasArrived) state.changed()
            state
        }

        /** Gives the question the file that was kept for it. False when the question is not there any more. */
        private suspend fun FormSession.take(arrived: ArrivedFile): Boolean {
            val question = find(arrived.question) as? QuestionNode ?: return false
            return try {
                setAnswer(question.id, Answer.File(arrived.file))
                true
            } catch (_: FormException) {
                false
            }
        }
    }
}
