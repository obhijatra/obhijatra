// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FinishedRecord
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.FormSource
import io.github.obhijatra.app.engine.api.QuestionNode
import org.junit.Assert.fail

/** Small forms for tests about one thing. */
internal object SmallForm {
    const val META = "<meta><instanceID/></meta>"

    /** [data] is what stands in the empty record, [model] more of the model: lists and translations. */
    fun xml(data: String, body: String, binds: String = "", model: String = ""): String = """
        <h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
            xmlns:jr="http://openrosa.org/javarosa" xmlns:odk="http://www.opendatakit.org/xforms">
        <h:head><h:title>Test</h:title><model><instance><data id="test" version="1">$data$META</data></instance>
        $model$binds<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
        </model></h:head><h:body>$body</h:body></h:html>
    """.trimIndent()

    fun input(name: String, label: String = name): String = "<input ref=\"/data/$name\"><label>$label</label></input>"

    fun photo(name: String): String = "<upload ref=\"/data/$name\" mediatype=\"image/*\"><label>$name</label></upload>"

    /** A field with a type and rules, given as attributes. */
    fun bind(name: String, attributes: String): String = "<bind nodeset=\"/data/$name\" $attributes/>"

    fun repeat(name: String, inside: String, attributes: String = ""): String =
        "<group ref=\"/data/$name\"><label>$name</label>" +
            "<repeat nodeset=\"/data/$name\" $attributes>$inside</repeat></group>"

    suspend fun load(xml: String, files: FormFiles = FormFiles.NONE): FormDefinition =
        JavaRosaFormEngine().load(FormSource(xml.toByteArray(), files))
}

internal suspend fun FormSession.question(path: String): QuestionNode =
    find(path) as? QuestionNode ?: error("$path is not a question")

internal suspend fun FormSession.answer(path: String, answer: Answer?) = setAnswer(question(path).id, answer)

internal suspend fun FormSession.finished(): FinishedRecord = (finalise() as FinaliseResult.Ready).record

internal suspend fun refusal(call: suspend () -> Unit): FormException {
    try {
        call()
    } catch (refused: FormException) {
        return refused
    }
    fail("The call must be refused.")
    error("unreachable")
}
