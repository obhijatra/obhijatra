// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.AnswerOutcome
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.Position
import io.github.obhijatra.app.engine.api.QuestionKind
import io.github.obhijatra.app.engine.api.QuestionState
import org.javarosa.core.model.Constants
import org.javarosa.core.model.FormIndex
import org.javarosa.core.model.SelectChoice
import org.javarosa.core.model.data.SelectOneData
import org.javarosa.core.model.data.helper.Selection
import org.javarosa.core.model.instance.TreeReference
import org.javarosa.form.api.FormEntryController
import org.javarosa.form.api.FormEntryModel
import org.javarosa.form.api.FormEntryPrompt

/** One form being filled, backed by JavaRosa's FormEntryController. Every call goes through [EngineDispatcher]. */
internal class JavaRosaFormSession(private val controller: FormEntryController) : FormSession {
    @Volatile
    private var closed = false

    override suspend fun current(): Position = engine {
        val model: FormEntryModel = controller.model
        positionAt(model.formIndex, model.event)
    }

    override suspend fun next(): Position = engine {
        val event = controller.stepToNextEvent()
        positionAt(controller.model.formIndex, event)
    }

    override suspend fun previous(): Position = engine {
        val event = controller.stepToPreviousEvent()
        positionAt(controller.model.formIndex, event)
    }

    override suspend fun answerSelectOne(value: String): AnswerOutcome = engine {
        val model: FormEntryModel = controller.model
        val index: FormIndex = model.formIndex
        check(model.getEvent(index) == FormEntryController.EVENT_QUESTION) { "The session is not at a question." }
        val prompt: FormEntryPrompt = model.getQuestionPrompt(index)
        check(prompt.controlType == Constants.CONTROL_SELECT_ONE) { "The current question is not select-one." }
        val choices: List<SelectChoice> = prompt.selectChoices ?: emptyList()
        val choice: SelectChoice? = choices.firstOrNull { it.value == value }
        if (choice == null) {
            AnswerOutcome.NOT_A_CHOICE
        } else {
            val selection: Selection = choice.selection()
            when (controller.answerQuestion(index, SelectOneData(selection), true)) {
                FormEntryController.ANSWER_OK -> AnswerOutcome.ACCEPTED
                FormEntryController.ANSWER_REQUIRED_BUT_EMPTY -> AnswerOutcome.REQUIRED_BUT_EMPTY
                FormEntryController.ANSWER_CONSTRAINT_VIOLATED -> AnswerOutcome.CONSTRAINT_VIOLATED
                else -> error("JavaRosa returned an unknown answer result.")
            }
        }
    }

    override fun close() {
        closed = true
    }

    private suspend fun <T> engine(block: () -> T): T {
        check(!closed) { "This form session is closed." }
        return EngineDispatcher.run(block)
    }

    private fun positionAt(index: FormIndex, event: Int): Position = when (event) {
        FormEntryController.EVENT_BEGINNING_OF_FORM -> Position.BeginningOfForm
        FormEntryController.EVENT_END_OF_FORM -> Position.EndOfForm
        FormEntryController.EVENT_GROUP -> Position.Group(pathOf(index))
        FormEntryController.EVENT_REPEAT -> Position.RepeatInstance(pathOf(index))
        FormEntryController.EVENT_PROMPT_NEW_REPEAT -> Position.RepeatPrompt(pathOf(index))
        FormEntryController.EVENT_QUESTION -> Position.Question(questionAt(index))
        else -> error("JavaRosa event $event is not handled yet (Wave 1 step 1).")
    }

    /** The form path without repeat positions, for example "/data/respondent_backgr/Id10013". */
    private fun pathOf(index: FormIndex): String {
        val reference: TreeReference = index.reference
        return reference.toString(false)
    }

    private fun questionAt(index: FormIndex): QuestionState {
        val prompt: FormEntryPrompt = controller.model.getQuestionPrompt(index)
        val kind = when (prompt.controlType) {
            Constants.CONTROL_SELECT_ONE -> QuestionKind.SELECT_ONE
            Constants.CONTROL_SELECT_MULTI -> QuestionKind.SELECT_MULTIPLE
            Constants.CONTROL_INPUT -> QuestionKind.INPUT
            else -> QuestionKind.OTHER
        }
        val choices: List<SelectChoice> =
            if (kind == QuestionKind.SELECT_ONE || kind == QuestionKind.SELECT_MULTIPLE) {
                prompt.selectChoices ?: emptyList()
            } else {
                emptyList()
            }
        return QuestionState(
            path = pathOf(index),
            kind = kind,
            required = prompt.isRequired,
            readOnly = prompt.isReadOnly,
            choiceValues = choices.map { it.value }
        )
    }
}
