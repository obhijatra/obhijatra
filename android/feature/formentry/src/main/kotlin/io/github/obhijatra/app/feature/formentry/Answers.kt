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

    /** The question last touched: for "Clear answer", and to check it when the person goes on to the next. */
    var current by mutableStateOf<NodeId?>(null)
        private set

    fun of(question: QuestionNode): Answer? = given[question.id].let { if (it == null) question.answer else it.answer }

    fun faultOf(question: QuestionNode): Fault? = faultOf(question, unread[question.id])

    fun unread(question: NodeId): Unread? = unread[question]

    fun unreadAmong(questions: Set<NodeId>): Set<NodeId> = unread.keys.toSet() intersect questions

    fun isKeeping(question: NodeId): Boolean = question in keeping

    // ---- Choosing ----

    fun give(question: QuestionNode, answer: Answer?, goOn: Boolean = false) {
        touch(question.id)
        val new = Given(answer)
        given[question.id] = new
        form.turn {
            try {
                set(question.id, answer)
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
        if (before != null && before != question && form.isShared) form.turn { check(before) }
    }

    fun arrive(question: NodeId?) {
        current = question
    }

    fun checkNow(question: NodeId) = form.turn { check(question) }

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
        form.turn {
            val name = session.newFileName(type, originalName)
            try {
                val size = form.host.keepFile(name, type, content)
                set(question.id, Answer.File(AnswerFile(name, type, size)))
                form.files += name
                then()
            } finally {
                keeping.remove(question.id)
            }
        }
    }
}

internal val FillState.isShared: Boolean
    get() = view.page?.ref?.kind.let { it == PageKind.GROUP || it == PageKind.FORM }
