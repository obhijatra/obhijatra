// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.annotation.StringRes
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.PageKind
import io.github.obhijatra.app.engine.api.QuestionNode
import java.io.InputStream
import kotlinx.coroutines.CancellationException

/** The answers on their way from the screen into the record. */
internal class Answers(private val form: FillState) {
    private val session = form.session

    /** What was just chosen, shown at once while the engine still works out what follows from it. */
    private class Given(val answer: Answer?)

    private val given = mutableStateMapOf<NodeId, Given>()
    private val unread = mutableStateMapOf<NodeId, Unread>()
    private val fields = HashMap<NodeId, TypedField>()

    /** Questions whose file is being kept, which can take a while. */
    private val keeping = mutableStateMapOf<NodeId, Unit>()

    /** Files that could not be kept, such as on a full disk: this is the only place where they still are. */
    private val waiting = mutableStateMapOf<NodeId, WaitingFile>()
    val waitingFiles: Collection<WaitingFile> get() = waiting.values

    /** The question last touched: for "Clear answer", and to check it when the person goes on to the next. */
    var current by mutableStateOf<NodeId?>(null)
        private set

    /** Told once by [JustHappened], for those who do not see it. */
    var news by mutableStateOf<News?>(null)
        private set

    fun of(question: QuestionNode): Answer? = given[question.id].let { if (it == null) question.answer else it.answer }

    fun faultOf(question: QuestionNode): Fault? = faultOf(question, unread[question.id])

    fun unread(question: NodeId): Unread? = unread[question]

    fun unreadAmong(questions: Set<NodeId>): Set<NodeId> = unread.keys.toSet() intersect questions

    fun isKeeping(question: NodeId): Boolean = question in keeping

    // ---- Choosing ----

    /** @param isNews the control does not say by itself how it stands now. */
    fun give(question: QuestionNode, answer: Answer?, goOn: Boolean = false, isNews: Boolean = false) {
        touch(question.id)
        val new = Given(answer)
        given[question.id] = new
        if (isNews) news = News(question.id, if (answer != null) News.Kind.CAME else News.Kind.GONE)
        form.turn {
            try {
                set(question.id, answer)
                // The form does not take it.
                if (question.id in unread) news = News(question.id, News.Kind.WRONG)
            } finally {
                if (given[question.id] === new) given.remove(question.id)
            }
            if (goOn && answer != null) form.goOnSoon()
        }
    }

    private suspend fun set(question: NodeId, answer: Answer?) {
        try {
            form.update(session.setAnswer(question, answer))
            unread.remove(question)
            form.changed()
        } catch (e: FormException) {
            if (e.code != FormErrorCode.ANSWER_INVALID && e.code != FormErrorCode.QUESTION_READONLY) throw e
            misread(question, R.string.fill_answer_refused, isTold = true)
        }
    }

    /** The record then holds nothing for the question, and not an older answer. */
    private suspend fun misread(question: NodeId, @StringRes words: Int, isTold: Boolean = false) {
        unread[question] = Unread(words, isTold)
        val isAnswered = form.questionNow(question)?.isAnswered ?: false
        if (isAnswered) form.update(session.setAnswer(question, null))
        form.changed()
    }

    fun clear(question: NodeId) = form.turn {
        fields[question]?.clear()
        set(question, null)
        news = News(question, News.Kind.GONE)
    }

    // ---- Typing ----

    /** The text boxes of a question; the same ones for as long as the form is open and they hold something. */
    fun field(question: QuestionNode, shown: List<String>, read: (List<String>) -> Reading): TypedField =
        fields.getOrPut(question.id) { TypedField(question.id, question.answer, shown, read) }.also { it.read = read }

    fun put(field: TypedField, texts: List<String>) {
        field.put(texts)
        leave(field)
    }

    /** The field has lost the focus. */
    fun leave(field: TypedField) {
        if (field.isDirty) form.turn { commit(field) }
    }

    /** Reads everything that was typed and not read yet. */
    suspend fun commitAll() = fields.values.filter { it.isDirty }.forEach { commit(it) }

    private suspend fun commit(field: TypedField) {
        if (!field.isDirty) return
        val texts = field.texts
        when (val reading = field.read(texts)) {
            is Reading.Wrong -> {
                misread(field.question, reading.words)
                field.settle(texts, null)
            }

            is Reading.Read -> {
                try {
                    set(field.question, reading.answer)
                    val question = form.questionNow(field.question)
                    if (question?.isReadBack == true) news = News(field.question, News.Kind.CAME)
                } catch (e: FormException) {
                    if (e.code != FormErrorCode.RULE_TOO_SLOW) throw e
                    // The record keeps the answer from before; the text waits here until it is changed.
                    unread[field.question] = Unread(R.string.android_form_trouble_slow, isTold = true)
                }
                field.settle(texts, form.questionNow(field.question)?.answer)
            }
        }
    }

    /** Only what cannot be read has to stay as it was typed; the rest is in the record. */
    fun forgetFields(except: Set<NodeId>) = fields.keys.retainAll { it in except || it in unread }

    // ---- Checking ----

    /** Something of this question was pressed or has the focus. On a page of several the one before is checked. */
    fun touch(question: NodeId) {
        val before = current
        current = question
        if (before != null && before != question && form.isShared) checkNow(before)
    }

    fun arrive(question: NodeId?) {
        current = question
        news = null
    }

    /** The person has gone on from it, on a page of several. */
    fun checkNow(question: NodeId) = form.turn {
        check(question)
        if (form.questionNow(question)?.let(::faultOf) != null) news = News(question, News.Kind.WRONG)
    }

    suspend fun check(question: NodeId) {
        fields[question]?.let { commit(it) }
        // Moving on may have been quicker.
        if (form.questionNow(question) == null) return
        tell(question)
        if (question !in unread) form.update(session.check(question))
    }

    fun tell(question: NodeId) {
        unread[question]?.let { unread[question] = it.copy(isTold = true) }
    }

    // ---- Files ----

    /** [content] may be opened more than once. [then] runs once the record has the file. */
    fun giveFile(
        question: QuestionNode,
        type: String,
        originalName: String?,
        content: () -> InputStream,
        then: () -> Unit = {}
    ) {
        touch(question.id)
        keeping[question.id] = Unit
        form.turn { if (keepFile(WaitingFile(question, type, originalName, content))) then() }
    }

    /**
     * First the file, then the answer that names it, then the draft with that answer, and only then what the
     * answer had before goes: wherever this breaks off, the record is whole. A file that cannot be kept waits
     * here, so that the person can make room and try again.
     */
    private suspend fun keepFile(file: WaitingFile): Boolean {
        val question = file.question
        keeping[question.id] = Unit
        form.changed()
        try {
            // An entry before this one may have gone since.
            val path = session.node(question.id)?.path ?: question.path
            val new = NewFile(session.newFileName(file.type, file.originalName), file.type, path, file.content)
            // Together: a save in between would store a draft that knows nothing of the file any more.
            form.save.apart {
                val size = form.host.keepFile(new, session.save())
                form.files += new.name
                set(question.id, Answer.File(AnswerFile(new.name, new.type, size)))
            }
            news = News(question.id, News.Kind.CAME)
            waiting.remove(question.id)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) { // Whatever it was, the person took this photo and has only this one.
            waiting[question.id] = WaitingFile(question, file.type, file.originalName, file.content, e)
            form.look(At.Top)
            return false
        } finally {
            keeping.remove(question.id)
        }
        form.save.now()
        return true
    }

    /** Tries once more to keep the files that wait. */
    suspend fun keepWaiting() = waiting.values.toList().forEach { keepFile(it) }

    fun keepWaitingSoon() = form.turn { keepWaiting() }

    fun forgetWaiting(question: NodeId) {
        waiting.remove(question)
    }
}

/** A file that a question was given and that is not stored. */
internal class WaitingFile(
    val question: QuestionNode,
    val type: String,
    val originalName: String?,
    val content: () -> InputStream,
    /** Why it could not be stored; null when nobody has tried yet. */
    val failure: Exception? = null
)

internal val FillState.isShared: Boolean
    get() = view.page?.ref?.kind.let { it == PageKind.GROUP || it == PageKind.FORM }
