// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.CalculationError
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.EntryAdded
import io.github.obhijatra.app.engine.api.EntryRemoved
import io.github.obhijatra.app.engine.api.FieldProblem
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FinishedRecord
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.GeoPoint
import io.github.obhijatra.app.engine.api.Move
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.OutlineItem
import io.github.obhijatra.app.engine.api.PageRef
import io.github.obhijatra.app.engine.api.ProblemKind
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.Removal
import io.github.obhijatra.app.engine.api.RepeatRef
import io.github.obhijatra.app.engine.api.Screen
import io.github.obhijatra.app.engine.api.SessionEvent
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.api.Summary
import java.util.concurrent.atomic.AtomicBoolean
import org.javarosa.core.model.condition.EvaluationContext
import org.javarosa.core.model.instance.TreeElement

/** One record being filled in. Made and used within [EngineDispatcher] only. */
internal class JavaRosaFormSession(
    private val model: FormModel,
    private val options: SessionOptions,
    private val giveBack: () -> Unit
) : FormSession,
    RuleHost {
    override val mode: SessionMode = options.mode
    private val form = model.form
    private val canWrite = mode != SessionMode.VIEW
    private val isClosed = AtomicBoolean(false)
    private val errors = RuleErrors()
    private val wordings = Wordings(model)
    private val choices = OfferedChoices(model, ChoiceLists(model, wordings, kotlin.random.Random.nextLong()))
    private val files = RecordFiles((options.draft?.files ?: options.record?.files).orEmpty(), options.now)

    /** Fields in which the form wants the place. */
    private val waitingForPlace = LinkedHashSet<TreeElement>()
    private val changes = RecordChanges(model, choices, waitingForPlace::add)
    private val start = RecordStart(model, changes, choices, options)
    private val tree: LiveTree
    private val entries: RepeatEntries
    private val pages: Pages
    private val snapshots: Snapshots
    private val overview: Overview
    private val judgement = Judgement(model, wordings)

    /** The last answer, while it breaks a rule. */
    private var doubtful: LiveQuestion? = null

    init {
        enter(isWholeForm = true)
        (options.language ?: options.draft?.language)?.let(wordings::use)
        start.open()
        tree = LiveTree(model, start.aside)
        entries = RepeatEntries(model, tree, changes, choices, start)
        followCounts()
        pages = Pages(tree, options.layout, canWrite) { changes.layoutChanges }
        snapshots = Snapshots(model, wordings, judgement, choices, files, canWrite)
        overview = Overview(tree, pages, snapshots, wordings, judgement, canWrite)
        options.draft?.let { returnTo(it.at) }
        tell(SessionEvent.Opened(options.now(), mode))
        tellPage()
    }

    private fun returnTo(place: String?) {
        if (place == null) pages.goTo(null)
        if (!place.isNullOrEmpty()) nodeAt(place)?.let(pages::pageOf)?.let(pages::goTo)
    }

    // ---- For the rules ----

    override val correctionId: String? get() = start.correctionId

    override fun now(): Long = options.now()

    override fun translated(id: String): String = wordings.translated(id, model.root.ref)?.plain.orEmpty()

    override fun choiceName(value: String, question: String, context: EvaluationContext): String {
        val here = context.contextRef
        // The path may name an entry: `/data/member[1]/skills`.
        val ref = Places.refOf(XPath.withoutPrefixes(question.trim()))
        val item = form.questions[Places.generic(ref.contextualize(here))] ?: return ""
        val node = model.nodesAt(ref, here).firstOrNull() ?: return ""
        return choices.of(item, node).choice(value, node.ref)?.label?.plain.orEmpty()
    }

    // ---- Every call ----

    private fun enter(isWholeForm: Boolean) {
        form.watch.host = this
        form.watch.errors = errors
        form.watch.deadline.startStep(isWholeForm)
    }

    private suspend fun <T> engine(isWholeForm: Boolean = false, work: () -> T): T {
        mustBeOpen()
        return EngineDispatcher.run {
            mustBeOpen()
            enter(isWholeForm)
            guarded(work)
        }
    }

    private fun mustBeOpen() {
        if (isClosed.get()) throw FormException(FormErrorCode.SESSION_CLOSED)
    }

    private fun tell(event: SessionEvent) = options.onEvent(event)

    private fun tellPage() = tell(SessionEvent.PageShown(options.now(), pages.current()?.let(::pathOf)))

    private fun pathOf(page: LivePage): String = page.node?.let(snapshots::pathOf).orEmpty()

    private fun shown(): Screen = overview.screen(waitingForPlace.isNotEmpty())

    // ---- Moving ----

    override suspend fun screen(): Screen = engine { shown() }

    override suspend fun next(leave: NodeId?): Move = engine {
        val page = pages.current() ?: return@engine Move.Moved(shown())
        val problems = overview.check(overview.questionsOn(page))
        if (problems.isNotEmpty()) {
            tell(SessionEvent.ProblemsFound(options.now(), problems.size))
            return@engine Move.Problems(shown(), problems)
        }
        val left = leave?.let(tree::find) as? LiveRepeat
        val next = pages.after(page, left)
        val repeat = pages.offersAnother(page, next, left)
        if (repeat != null) {
            val ref = RepeatRef(repeat.id, snapshots.pathOf(repeat), snapshots.labelOf(repeat), repeat.entries.size)
            return@engine Move.AddAnother(shown(), ref)
        }
        Move.Moved(show(next))
    }

    private fun show(page: LivePage?): Screen {
        pages.goTo(page)
        tellPage()
        return shown()
    }

    override suspend fun previous(): Screen? = engine { pages.before(pages.current())?.let(::show) }

    override suspend fun goTo(node: NodeId): Screen? = engine { tree.find(node)?.let(::showNode) }

    override suspend fun goTo(path: String): Screen? = engine { nodeAt(path)?.let(::showNode) }

    private fun showNode(node: LiveNode): Screen? = pages.pageOf(node)?.let(::show)

    override suspend fun goToEnd(): Screen = engine { show(null) }

    // ---- Answers ----

    private fun questionWith(id: NodeId): LiveQuestion =
        (tree.find(id) as? LiveQuestion)?.takeIf { !it.item.isNote } ?: throw unknown(id.value)

    private fun unknown(field: String) = FormException(FormErrorCode.FIELD_UNKNOWN, mapOf("field" to field))

    override suspend fun setAnswer(question: NodeId, answer: Answer?): Screen = engine {
        val node = questionWith(question)
        if (snapshots.isReadOnly(node)) {
            throw FormException(
                FormErrorCode.QUESTION_READONLY,
                mapOf("field" to node.item.field)
            )
        }
        val text = if (answer == null) "" else encoded(node, answer)
        if (answer is Answer.File) files.put(answer.file)
        if (text != Values.written(node.element)) change(node, text)
        if (judgement.kindOf(node) == null) node.isTold = false
        shown()
    }

    private fun encoded(node: LiveQuestion, answer: Answer): String = try {
        if (answer is Answer.File && !RecordFiles.isSafe(answer.file.name)) throw Refused("the file name is not safe")
        val text = Answers.encode(node.item.type, answer, node.item.settings.range) {
            choices.of(node.item, node.element).values
        }
        Values.inField(text, node.element.dataType)
    } catch (e: Refused) {
        val details = mapOf("field" to node.item.field, "reason" to e.message.orEmpty())
        throw FormException(FormErrorCode.ANSWER_INVALID, details, e)
    }

    private fun change(node: LiveQuestion, text: String) {
        val before = Values.written(node.element)
        try {
            changes.write(node.element, text)
            doubtful = node.takeIf { judgement.kindOf(it) == ProblemKind.CONSTRAINT }
            followCounts()
        } catch (e: RuntimeException) {
            if (e.isTooSlow) takeBack(node, before)
            throw e
        }
        tell(SessionEvent.Changed(options.now(), snapshots.pathOf(node)))
    }

    /** An answer that the person was told could not be taken must not stay, nor what already followed from it. */
    private fun takeBack(node: LiveQuestion, before: String) {
        form.watch.deadline.startStep(isWholeForm = false)
        try {
            changes.write(node.element, before)
        } catch (e: RuntimeException) {
            // The answer is back by now. Only rules that are too slow without it as well have not followed.
            if (!e.isTooSlow) throw e
        }
    }

    private fun followCounts() {
        if (canWrite) entries.followCounts { doubtful?.let(judgement::kindOf) != null }
    }

    override suspend fun check(question: NodeId): Screen = engine {
        overview.check(listOf(questionWith(question)))
        shown()
    }

    override fun newFileName(type: String, originalName: String?): String = files.newName(type, originalName)

    override suspend fun attach(field: String, file: AnswerFile?) = engine {
        val ref = "/${form.rootName}/$field"
        val node = if (form.fields[ref]?.isFile == true) model.nodesAt(Places.refOf(ref)).firstOrNull() else null
        if (node == null || !canWrite) throw unknown(field)
        if (file != null && !RecordFiles.isSafe(file.name)) {
            val details = mapOf("field" to field, "reason" to "the file name is not safe")
            throw FormException(FormErrorCode.ANSWER_INVALID, details)
        }
        file?.let(files::put)
        changes.write(node, file?.name.orEmpty())
    }

    override suspend fun putPlace(place: GeoPoint?): Screen = engine {
        val text =
            place?.let { Answers.encode(QuestionType.GEOPOINT, Answer.Place(it), null) { emptyList() } }.orEmpty()
        val waiting = waitingForPlace.toList()
        waitingForPlace.clear()
        for (node in waiting) changes.write(node, text)
        followCounts()
        shown()
    }

    // ---- Repeats ----

    private fun mayChange(repeat: LiveRepeat) {
        if (repeat.canChange(canWrite)) return
        throw FormException(FormErrorCode.REPEAT_FIXED, mapOf("field" to repeat.item.field))
    }

    override suspend fun addEntry(repeat: NodeId, after: NodeId?): EntryAdded = engine {
        val node = tree.find(repeat) as? LiveRepeat ?: throw unknown(repeat.value)
        mayChange(node)
        val before = after?.let { tree.find(it) as? LiveEntry ?: throw unknown(it.value) }
        added(entries.add(node, before?.position ?: node.entries.size))
    }

    private fun added(entry: LiveEntry): EntryAdded {
        followCounts()
        tell(SessionEvent.Added(options.now(), snapshots.pathOf(entry)))
        return EntryAdded(entry.id, shown())
    }

    override suspend fun removeEntry(entry: NodeId): EntryRemoved = engine {
        val node = tree.find(entry) as? LiveEntry ?: throw unknown(entry.value)
        mayChange(node.repeat)
        val path = snapshots.pathOf(node)
        val removal = entries.takeOut(node)
        followCounts()
        tell(SessionEvent.Removed(options.now(), path))
        EntryRemoved(removal, shown())
    }

    override suspend fun putBack(removal: Removal): EntryAdded = engine {
        val taken = (removal as? TakenOut)?.takeIf { it.entry.isTakenOut && tree.find(it.repeat.id) === it.repeat }
            ?: throw unknown("")
        mayChange(taken.repeat)
        entries.putBack(taken)
        added(taken.entry)
    }

    // ---- Looking ----

    override suspend fun setLanguage(name: String): Screen = engine {
        var isKnown = false
        if (canWrite) changes.sayAgain { isKnown = wordings.use(name) } else isKnown = wordings.use(name)
        followCounts()
        if (isKnown) tell(SessionEvent.LanguageSet(options.now(), wordings.language))
        shown()
    }

    override suspend fun node(id: NodeId): FormNode? = engine { tree.find(id)?.let(snapshots::of) }

    override suspend fun find(path: String): FormNode? = engine { nodeAt(path)?.let(snapshots::of) }

    private fun nodeAt(path: String): LiveNode? {
        val isPath = path.startsWith('/')
        val field = if (isPath) Places.field(path.replace(POSITION, "")) else path
        return tree.nodes.everything().firstOrNull { node ->
            field.isNotEmpty() && node.item.field == field && (!isPath || snapshots.pathOf(node) == path)
        }
    }

    override suspend fun pages(): List<PageRef> = engine(isWholeForm = true) { pages.all().map(overview::refOf) }

    override suspend fun outline(): List<OutlineItem> = engine(isWholeForm = true) { overview.outline() }

    override suspend fun summary(): Summary = engine(isWholeForm = true) { overview.summary() }

    override suspend fun problems(): List<FieldProblem> = engine(isWholeForm = true) { overview.problems() }

    override suspend fun ruleErrors(): List<CalculationError> = engine(isWholeForm = true) {
        // What an answer must be is looked at only when somebody asks.
        overview.problems()
        errors.of(model)
    }

    // ---- The record ----

    override suspend fun save(): Draft = engine(isWholeForm = true) {
        val aside = entries.aside()
        val xml = RecordWriter.draft(model.root, form.names, start.replaced, aside)
        val named = named(filesIn(alsoHidden = true) + aside.files()).mapNotNull(files::own)
        Draft(xml, pages.current()?.let(::pathOf), wordings.language, named)
    }

    override suspend fun finalise(): FinaliseResult = engine(isWholeForm = true) {
        followCounts()
        val problems = overview.check(questionsIn(tree.nodes))
        if (problems.isNotEmpty()) {
            tell(SessionEvent.ProblemsFound(options.now(), problems.size))
            return@engine FinaliseResult.Problems(problems)
        }
        if (canWrite) start.finish()
        val (here, missing) = named(filesIn(alsoHidden = false)).partition { files.own(it) != null }
        val record = FinishedRecord(
            xml = RecordWriter.record(model.root, form.names, start.replaced),
            instanceId = start.instanceId().orEmpty(),
            instanceName = start.meta("instanceName"),
            files = here.mapNotNull(files::own),
            missingFiles = missing,
            errors = errors.of(model)
        )
        tell(SessionEvent.Finalised(options.now()))
        FinaliseResult.Ready(record)
    }

    /** What is for a file in the record, also in fields that no question asks for, such as `meta/audit`. */
    private fun filesIn(alsoHidden: Boolean): List<TreeElement> = form.fields.filterValues(FieldType::isFile).keys
        .flatMap { model.nodesAt(Places.refOf(it)) }
        .filter { alsoHidden || it.isRelevant }

    /** The names of the files that people gave there. */
    private fun named(fields: List<TreeElement>): List<String> =
        fields.map(Values::written).filter { it.isNotEmpty() && !RecordFiles.isOfForm(it) }.distinct()

    override fun close() {
        if (isClosed.compareAndSet(false, true)) giveBack()
    }

    private companion object {
        val POSITION = Regex("""\[\d+]""")
    }
}
