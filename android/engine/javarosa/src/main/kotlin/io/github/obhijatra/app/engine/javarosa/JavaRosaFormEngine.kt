// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.AskedQuestion
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.FormSource
import io.github.obhijatra.app.engine.api.ListPart
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.javarosa.core.services.PropertyManager
import org.kxml2.kdom.Document
import org.kxml2.kdom.Element

/**
 * The facade's JavaRosa implementation (ADR-18 D2, D7.1). Every JavaRosa call runs through [EngineDispatcher], one at
 * a time. Rule for this module: name every JavaRosa type explicitly (no inferred JavaRosa types), so the import list
 * is the touchpoint list (ENGINE-TOUCHPOINTS.md).
 *
 * The form engine is asked for three things only: to hold the record, to work out XPath rules, and to know which rules
 * follow from an answer. Everything a person sees is made here.
 */
class JavaRosaFormEngine : FormEngine {
    override suspend fun load(source: FormSource): FormDefinition {
        // The safety checks never touch JavaRosa, and run off the caller's thread.
        val document: Document =
            withContext(Dispatchers.Default) { Xml.read(source.xform, FormErrorCode.FORM_NOT_XML) }
        return EngineDispatcher.run {
            // So that `property()` gives nothing, instead of failing for want of a place to look.
            PropertyManager.setPropertyManager(NoDeviceProperties)
            guarded {
                val form = FormReader(document, ListFiles(source.files)).read()
                JavaRosaFormDefinition(form, source.lastSaved?.let { RecordReader.parse(it, form.id) })
            }
        }
    }
}

/** Turns what can go wrong anywhere in the engine into what the facade promises. */
internal fun <T> guarded(work: () -> T): T = try {
    work()
} catch (e: FormException) {
    throw e
} catch (e: StackOverflowError) {
    val reason = "a rule or a list in it is nested too deeply"
    throw FormException(FormErrorCode.FORM_UNUSABLE, mapOf("reason" to reason), e)
} catch (e: RuntimeException) {
    val known = generateSequence<Throwable>(e) { it.cause }.take(MOST_CAUSES).firstOrNull { it is FormException }
    if (known != null) throw known
    if (e.isTooSlow) throw FormException(FormErrorCode.RULE_TOO_SLOW, cause = e)
    throw FormException(FormErrorCode.FORM_UNUSABLE, mapOf("reason" to (e.message ?: e.javaClass.simpleName)), e)
}

private const val MOST_CAUSES = 20

internal class JavaRosaFormDefinition(private val form: ParsedForm, private var lastSaved: Element?) : FormDefinition {
    override val id = form.id
    override val version = form.version
    override val title = form.title
    override val languages = form.languages
    override val style = form.style
    override val audit = form.audit
    override val recordAudio = form.recordAudio
    override val encryptionKey = form.encryptionKey
    override val usesLocation = form.actions.any(FormAction::takesPlace)
    override val usesLastSaved = form.lastSavedLists.isNotEmpty()
    override val questions: List<AskedQuestion> = form.layout.all()
        .filterIsInstance<QuestionItem>()
        .filter { !it.isNote && it.appearance.list != ListPart.LABELS }
        .map { AskedQuestion(it.field, it.type, it.appearance, it.ref in form.alwaysRequired) }
        .toList()

    /**
     * Forms in the engine that no session uses now. Reading one takes long, and it can hold one record at a time. One
     * is made at once: it finds rules that depend on each other, for which a form has to be refused.
     */
    private val idle = arrayListOf(FormModel(form, isForViewing = false, lastSaved))

    override suspend fun setLastSaved(xml: String?) = EngineDispatcher.run {
        lastSaved = guarded { xml?.let { RecordReader.parse(it, form.id) } }
    }

    override suspend fun open(options: SessionOptions): FormSession = EngineDispatcher.run {
        guarded {
            val model = take(options.mode == SessionMode.VIEW)
            try {
                JavaRosaFormSession(model, options, giveBack = { EngineDispatcher.later { giveBack(model) } })
            } catch (e: Throwable) {
                giveBack(model)
                throw e
            }
        }
    }

    private fun take(isForViewing: Boolean): FormModel {
        // One that knows another last record is of no use any more.
        idle.removeAll { it.lastSaved !== lastSaved }
        val found =
            idle.firstOrNull { it.isForViewing == isForViewing } ?: return FormModel(form, isForViewing, lastSaved)
        idle.remove(found)
        return found
    }

    private fun giveBack(model: FormModel) {
        if (idle.any { it.isForViewing == model.isForViewing }) return
        model.renew()
        idle.add(model)
    }
}
