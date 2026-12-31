// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import org.kxml2.kdom.Document
import org.kxml2.kdom.Node

/** Reads a form's XML into a [ParsedForm], and refuses it by name when something in it could not work here. */
internal class FormReader(xform: Document, private val files: ListFiles) {
    private val form = FormParts(xform)
    private val languages = FormSettings.languages(form)
    private val repeats: Set<String> = form.inBody("repeat").mapNotNull(FormParts::refOf).toSet()
    private val watch = RuleWatch(Places(repeats))

    fun read(): ParsedForm {
        addInstanceId()
        setTypes()
        val lists = ListSources(form, files)
        val rules = RuleReader(FormFacts(repeats, contents(), form.version), watch, lists)
        val phrases = PhraseReader(rules)
        val translations = phrases.translations(form, languages)
        val default = languages.firstOrNull { it.isDefault }?.name.orEmpty()
        val choices = ChoiceReader(rules, phrases, lists, translations, default)
        val layout = LayoutReader(form, rules, phrases, choices).read()
        val binds = form.binds.values.filter { form.has(it.ref) }
        val bound = binds.flatMap { rulesOf(it, rules) }
        val checks = binds.mapNotNull { bind -> checkOf(bind, rules, phrases)?.let { bind.ref to it } }.toMap()
        val actions = ActionReader(form, rules)
        val doing = actions.actions()
        rules.mustKnowAll()
        watch.files = files
        return ParsedForm(
            id = form.id,
            version = form.version,
            title = form.title,
            rootName = form.root.name,
            languages = languages,
            style = FormSettings.style(form),
            audit = FormSettings.audit(form),
            recordAudio = FormSettings.recordAudio(form),
            encryptionKey = FormSettings.encryptionKey(form),
            layout = layout,
            translations = translations,
            rules = bound,
            checks = checks,
            actions = doing,
            preloads = actions.preloads(),
            fields = form.leaves.associateWith { FieldType(form.bindOf(it).type) },
            alwaysRequired = binds
                .filter { it.setting("required")?.let(LayoutReader::isAlways) == true }
                .map { it.ref }
                .toSet(),
            repeats = repeats,
            lists = lists.buildAll(),
            lastSavedLists = lists.lastSaved,
            watch = watch,
            names = RecordNames.of(form.root),
            skeleton = Skeleton(form, repeats)
        )
    }

    /** Every record needs an ID of its own, also when an older form does not ask for one. */
    private fun addInstanceId() {
        val meta = form.root.first("meta") ?: newElement("meta").also {
            it.namespace = OPENROSA
            form.root.addChild(Node.ELEMENT, it)
        }
        if (meta.first("instanceID") != null) return
        val id = newElement("instanceID")
        id.namespace = meta.namespace
        meta.addChild(Node.ELEMENT, id)
        form.collectAgain()
    }

    private fun setTypes() {
        for (control in form.inBody(*Controls.NAMES.toTypedArray())) {
            val bind = form.bindOf(FormParts.refOf(control) ?: continue)
            bind.type = Controls.dataType(control, bind.type)
        }
        for (bind in form.binds.values) if (bind.type !in TYPES) bind.type = "string"
    }

    private fun contents(): Map<String, Content> = form.leaves.associateWith { ref ->
        val bind = form.bindOf(ref)
        val calculation = bind.setting("calculate")?.let(XPath::readOrNull)
        when {
            calculation != null -> if (RuleWriter.isYesOrNo(calculation)) Content.YES_OR_NO else Content.CALCULATED
            bind.type == "int" || bind.type == "decimal" -> Content.NUMBER
            else -> Content.TEXT
        }
    }

    private fun rulesOf(bind: Bind, rules: RuleReader): List<BoundRule> = KINDS.mapNotNull { (name, kind) ->
        val text = bind.setting(name)?.takeUnless { kind != RuleKind.CALCULATE && isConstant(it) }
        text?.let { BoundRule(bind.ref, rules.read(it, bind.ref, kind, bind.type)) }
    }

    private fun checkOf(bind: Bind, rules: RuleReader, phrases: PhraseReader): Check? {
        val constraint = bind.setting("constraint")?.let { rules.read(it, bind.ref, RuleKind.CONSTRAINT) }
        val constraintMessage = bind.setting("constraintMsg", JAVAROSA)?.let(phrases::message)
        val requiredMessage = bind.setting("requiredMsg", JAVAROSA)?.let(phrases::message)
        if (constraint == null && requiredMessage == null) return null
        return Check(constraint, constraintMessage, requiredMessage)
    }

    companion object {
        private val KINDS = listOf(
            "calculate" to RuleKind.CALCULATE,
            "relevant" to RuleKind.RELEVANT,
            "required" to RuleKind.REQUIRED,
            "readonly" to RuleKind.READONLY
        )
        private val TYPES = setOf(
            "string", "int", "decimal", "date", "time", "dateTime", "boolean",
            "geopoint", "geotrace", "geoshape", "barcode", "binary"
        )

        /** Always the same, so that nothing has to be worked out again and again. */
        fun isConstant(rule: String): Boolean = LayoutReader.isAlways(rule) || LayoutReader.isNever(rule)
    }
}
