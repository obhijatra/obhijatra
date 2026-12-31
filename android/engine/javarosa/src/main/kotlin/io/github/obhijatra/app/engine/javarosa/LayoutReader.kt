// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.ListPart
import io.github.obhijatra.app.engine.api.QuestionSettings
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.RangeSettings
import org.kxml2.kdom.Element

/** Elements of the body that ask or show something. */
internal object Controls {
    val NAMES = setOf("input", "secret", "select1", "select", "rank", "range", "upload", "trigger")

    /** What may stand between them and is read elsewhere, or says nothing to the person. */
    private val OTHERS = setOf(
        "label", "hint", "help", "alert", "item", "itemset", "value",
        "setvalue", "setgeopoint", "recordaudio", "action", "send", "extension"
    )

    private val INPUT_TYPES = mapOf(
        "int" to QuestionType.INTEGER,
        "decimal" to QuestionType.DECIMAL,
        "date" to QuestionType.DATE,
        "time" to QuestionType.TIME,
        "dateTime" to QuestionType.DATETIME,
        "geopoint" to QuestionType.GEOPOINT,
        "geotrace" to QuestionType.GEOTRACE,
        "geoshape" to QuestionType.GEOSHAPE,
        "barcode" to QuestionType.BARCODE
    )
    private val MEDIA =
        mapOf("image" to QuestionType.IMAGE, "audio" to QuestionType.AUDIO, "video" to QuestionType.VIDEO)

    /** A form with a question that nobody can answer here must not be opened: its records would be incomplete. */
    fun mustKnow(element: Element) {
        val media = element.attribute("mediatype").orEmpty()
        val isKnown =
            element.name in NAMES || element.name in OTHERS || element.name == "group" || element.name == "repeat"
        if (isKnown && !media.startsWith("osm/")) return
        val kind = if (isKnown) media else element.name
        val place = FormParts.refOf(element)?.let { " ($it)" }.orEmpty()
        val reason = "this app has no question of the kind \"$kind\"$place"
        throw FormException(FormErrorCode.FORM_UNUSABLE, mapOf("reason" to reason))
    }

    fun typeOf(control: Element, bind: Bind): QuestionType = when (control.name) {
        "select1" -> QuestionType.SELECT_ONE

        "select" -> QuestionType.SELECT_MULTIPLE

        "rank" -> QuestionType.RANK

        "range" -> QuestionType.RANGE

        "trigger" -> QuestionType.ACKNOWLEDGE

        "upload" -> MEDIA[control.attribute("mediatype").orEmpty().substringBefore('/')] ?: QuestionType.FILE

        // A text question with a query over a file is a choice from a list.
        else -> if (control.attribute("query") !=
            null
        ) {
            QuestionType.SELECT_ONE
        } else {
            INPUT_TYPES[bind.type] ?: QuestionType.TEXT
        }
    }

    /** The type that the field needs for this control, whatever the form says. */
    fun dataType(control: Element, type: String): String = when (control.name) {
        "select1", "select", "rank", "trigger" -> "string"

        "upload" -> "binary"

        "range" -> when {
            type == "int" || type == "decimal" -> type
            listOf("start", "end", "step").any { '.' in control.attribute(it).orEmpty() } -> "decimal"
            else -> "int"
        }

        else -> if (control.attribute("query") != null) "string" else type
    }

    fun settings(control: Element, bind: Bind): QuestionSettings {
        fun number(name: String, namespace: String = "") = control.setting(name, namespace)?.toDoubleOrNull()
        val range = RangeSettings(
            start = number("start") ?: 0.0,
            end = number("end") ?: MOST_OF_RANGE,
            step = number("step")?.let(Math::abs)?.takeIf { it > 0 } ?: 1.0,
            tickInterval = number("tick-interval", ODK),
            placeholder = number("placeholder", ODK),
            ticks = emptyList()
        )
        return QuestionSettings(
            rows = number("rows"),
            accuracyThreshold = number("accuracyThreshold"),
            unacceptableAccuracyThreshold = number("unacceptableAccuracyThreshold"),
            allowMockAccuracy = bind.setting("allow-mock-accuracy", ODK) == "true",
            maxPixels = bind.setting("max-pixels", OPENROSA)?.toDoubleOrNull(),
            quality = bind.setting("quality", ODK),
            incremental = control.setting("incremental") == "true",
            autoplay = control.setting("autoplay")?.takeIf { it == "audio" || it == "video" },
            accept = control.setting("accept") ?: control.setting("mediatype"),
            range = range.takeIf { control.name == "range" }
        )
    }

    fun appearanceOf(vararg elements: Element?): Appearance = AppearanceReader.read(
        elements.filterNotNull().joinToString(" ") { element ->
            val intent = element.setting("intent")?.takeIf { it.startsWith("ex:") }.orEmpty()
            val masked = if (element.name == "secret") "masked" else ""
            "${element.attribute("appearance").orEmpty()} $masked $intent"
        }.trim()
    )

    private const val MOST_OF_RANGE = 10.0
}

/** Reads the form's body into what people see, in its order. */
internal class LayoutReader(
    private val form: FormParts,
    private val rules: RuleReader,
    private val phrases: PhraseReader,
    private val choices: ChoiceReader
) {
    private val seen = HashSet<String>()
    private var sections = 0

    /** Questions are counted within their section: a group at the top. */
    private class Counter(val section: Int?) {
        var questions = 0
    }

    fun read(): List<LayoutItem> {
        val loose = Counter(null)
        return form.body.elements.mapNotNull { item(it, loose, isTop = true) }
    }

    private fun item(element: Element, counter: Counter, isTop: Boolean): LayoutItem? {
        Controls.mustKnow(element)
        if (element.name in Controls.NAMES) return question(element, counter)
        if (element.name != "group" && element.name != "repeat") return null
        val inside = if (isTop) Counter(++sections) else counter
        val repeat = if (element.name == "repeat") element else onlyRepeat(element)
        if (repeat != null) return repeat(repeat, element.takeIf { it !== repeat }, inside)
        val ref = FormParts.refOf(element)?.takeIf(form::has).orEmpty()
        return GroupItem(
            ref,
            Controls.appearanceOf(element),
            phrases.inside(element, "label", ref),
            inside.section,
            children(element, inside)
        )
    }

    private fun children(element: Element, counter: Counter): List<LayoutItem> =
        element.elements.mapNotNull { item(it, counter, isTop = false) }

    /** A repeat is written as a group around a `repeat`; the two are one thing to the person. */
    private fun onlyRepeat(group: Element): Element? {
        val inside = group.elements.filter { it.name != "label" && it.name != "hint" }
        val repeat = inside.singleOrNull()?.takeIf { it.name == "repeat" } ?: return null
        val ref = FormParts.refOf(group)
        return repeat.takeIf { ref == null || ref == FormParts.refOf(it) }
    }

    private fun repeat(repeat: Element, wrapper: Element?, counter: Counter): LayoutItem {
        val ref = mustBeInForm(repeat)
        val label = wrapper?.let { phrases.inside(it, "label", ref) } ?: phrases.inside(repeat, "label", ref)
        return RepeatItem(
            ref,
            Controls.appearanceOf(wrapper, repeat),
            label,
            counter.section,
            children(repeat, counter),
            repeat.setting("count", JAVAROSA)?.let { count(it, ref) },
            isFixed = repeat.setting("noAddRemove", JAVAROSA)?.startsWith("true") == true
        )
    }

    /** Null where the form names the repeat itself: then people add the entries. */
    private fun count(text: String, repeat: String): EntryCount? {
        val field = XPath.resolve(repeat, XPath.withoutPrefixes(text))
        if (field == repeat) return null
        val canHoldWords = form.has(field) && form.bindOf(field).type !in NUMBERS
        return EntryCount(rules.read(text, repeat, RuleKind.SHOWN), canHoldWords)
    }

    private fun question(control: Element, counter: Counter): LayoutItem {
        val ref = mustBeInForm(control)
        if (!seen.add(ref)) {
            throw FormException(FormErrorCode.FORM_DUPLICATE_QUESTION, mapOf("field" to Places.field(ref)))
        }
        val bind = form.bindOf(ref)
        val isNote = control.name in TEXTS && bind.setting("readonly")?.let(::isAlways) == true
        val appearance = Controls.appearanceOf(control)
        val isAsked = !isNote && appearance.list != ListPart.LABELS
        val type = Controls.typeOf(control, bind)
        return QuestionItem(
            ref,
            appearance,
            phrases.inside(control, "label", ref),
            counter.section,
            if (isAsked) ++counter.questions else null,
            type,
            Controls.settings(control, bind),
            phrases.inside(control, "hint", ref),
            if (type in WITH_CHOICES) choices.read(control, ref, appearance.search) else null,
            isNote
        )
    }

    private fun mustBeInForm(element: Element): String {
        val ref = FormParts.refOf(element)
        if (ref != null && form.has(ref)) return ref
        val reason = "the ${element.name} ${ref?.let { "\"$it\"" } ?: "without a field"} is not in the form's record"
        throw FormException(FormErrorCode.FORM_UNUSABLE, mapOf("reason" to reason))
    }

    companion object {
        private val TEXTS = setOf("input", "secret")
        private val NUMBERS = setOf("int", "decimal")
        private val WITH_CHOICES = setOf(
            QuestionType.SELECT_ONE,
            QuestionType.SELECT_MULTIPLE,
            QuestionType.RANK,
            QuestionType.RANGE
        )
        private val ALWAYS = Regex("""^\s*true\s*\(\s*\)\s*$""")
        private val NEVER = Regex("""^\s*false\s*\(\s*\)\s*$""")

        fun isAlways(rule: String): Boolean = ALWAYS.matches(rule)

        fun isNever(rule: String): Boolean = NEVER.matches(rule)
    }
}
