// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.io.ByteArrayInputStream
import org.javarosa.core.model.Constants
import org.javarosa.core.model.FormDef
import org.javarosa.core.model.SelectChoice
import org.javarosa.core.model.data.IAnswerData
import org.javarosa.core.model.data.IntegerData
import org.javarosa.core.model.data.SelectOneData
import org.javarosa.core.model.instance.InstanceInitializationFactory
import org.javarosa.core.services.PropertyManager
import org.javarosa.form.api.FormEntryController
import org.javarosa.form.api.FormEntryModel
import org.javarosa.form.api.FormEntryPrompt
import org.javarosa.model.xform.XFormsModule
import org.javarosa.xform.util.XFormUtils
import org.junit.Assert.assertEquals

/**
 * The same walk through a form as the form engine makes it by itself, without anything of this module: what a person
 * would be asked is not a matter of our own opinion.
 */
internal class PlainWalk(bytes: ByteArray, consentPath: String?, private val answers: Answering) {
    /** Paths of the questions and notes in the order they come. */
    val questions = ArrayList<String>()

    /** The number of steps until consent was asked for, and what came six steps later. */
    var consentStep = -1
        private set
    var pathAtConsentPlusSix = ""
        private set

    init {
        PropertyManager.setPropertyManager(NoDeviceProperties)
        XFormsModule().registerModule()
        val form: FormDef = XFormUtils.getFormFromInputStream(ByteArrayInputStream(bytes))
        val controller = FormEntryController(FormEntryModel(form))
        form.initialize(true, InstanceInitializationFactory())
        var step = 0
        var event = controller.stepToNextEvent()
        while (event != FormEntryController.EVENT_END_OF_FORM) {
            step++
            val path = controller.model.formIndex.reference.toString(false)
            if (event == FormEntryController.EVENT_QUESTION) questions.add(path)
            if (consentStep > 0 && step == consentStep + 6) pathAtConsentPlusSix = path
            if (path == consentPath) consentStep = step
            if (event == FormEntryController.EVENT_QUESTION) answer(controller, path)
            event = controller.stepToNextEvent()
        }
    }

    private fun answer(controller: FormEntryController, path: String) {
        val prompt: FormEntryPrompt = controller.model.questionPrompt
        val isChoice = prompt.controlType == Constants.CONTROL_SELECT_ONE
        val choices: List<SelectChoice> = if (isChoice) prompt.selectChoices else emptyList()
        val answer = answers.at(path, choices.map { it.value }) ?: return
        val data: IAnswerData = if (isChoice) {
            SelectOneData(choices.first { it.value == answer }.selection())
        } else {
            IntegerData(answer.toInt())
        }
        assertEquals(FormEntryController.ANSWER_OK, controller.answerQuestion(data, true))
    }
}

/** What a walk answers: one of [choices], or a whole number where there are none. Null leaves the question blank. */
internal fun interface Answering {
    fun at(path: String, choices: List<String>): String?
}
