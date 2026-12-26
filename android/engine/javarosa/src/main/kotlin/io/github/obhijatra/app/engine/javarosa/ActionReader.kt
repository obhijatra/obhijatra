// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.kxml2.kdom.Element

/** When the form writes something into the record by itself. */
internal enum class Moment(val event: String) {
    FIRST_LOAD("odk-instance-first-load"),
    LOAD("odk-instance-load"),
    NEW_REPEAT("odk-new-repeat"),
    VALUE_CHANGED("xforms-value-changed"),
    FINISH("xforms-revalidate")
}

/** Something the form writes into the record by itself: `setvalue`, or `setgeopoint` for the place. */
internal class FormAction(
    val ref: String,
    val moments: Set<Moment>,
    /** Null when it is the words in [text]. */
    val rule: GuardedRule?,
    val text: String,
    val takesPlace: Boolean,
    /** The question that it stands in, for [Moment.VALUE_CHANGED]. */
    val question: String?
)

/** A value that the app gives, not the form: the time, the person, the phone. */
internal class Preload(val ref: String, val source: String, val setting: String)

internal class ActionReader(private val form: FormParts, private val rules: RuleReader) {
    fun actions(): List<FormAction> = (form.model.everythingInside() + form.body.everythingInside())
        .filter {
            (it.name == "setvalue" && it.namespace == XFORMS) || (it.name == "setgeopoint" && it.namespace == ODK)
        }
        .mapNotNull(::action)

    private fun action(element: Element): FormAction? {
        val ref = FormParts.refOf(element)?.takeIf(form::has) ?: return null
        val events = eventsOf(element)
        val moments =
            Moment.entries.filter { it.event in events || (it == Moment.LOAD && XFORMS_READY in events) }.toSet()
        if (moments.isEmpty()) return null
        val takesPlace = element.name == "setgeopoint"
        val rule = element.setting("value")?.takeIf { !takesPlace }
        return FormAction(
            ref,
            moments,
            rule?.let { rules.read(it, ref, RuleKind.CALCULATE, form.bindOf(ref).type) },
            element.words,
            takesPlace,
            (element.parent as? Element)?.takeIf { it.name in Controls.NAMES }?.let(FormParts::refOf)
        )
    }

    private fun eventsOf(element: Element): List<String> = (0 until element.attributeCount)
        .filter { element.getAttributeName(it) == "event" }
        .flatMap { element.getAttributeValue(it).split(' ') }

    fun preloads(): List<Preload> = form.binds.values.filter { form.has(it.ref) }.mapNotNull { bind ->
        val source = bind.setting("preload", JAVAROSA) ?: return@mapNotNull null
        Preload(bind.ref, source, bind.setting("preloadParams", JAVAROSA).orEmpty())
    }

    private companion object {
        const val XFORMS_READY = "xforms-ready"
    }
}
